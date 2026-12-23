//go:build windows

// Package everything queries the Everything client through its Unicode
// WM_COPYDATA IPC, without shipping an SDK DLL.
package everything

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/locales"
)

const (
	wmCopyData      = 0x004A
	everythingClass = "EVERYTHING_TASKBAR_NOTIFICATION"
	everythingTag   = 0x464C
	maxReplyBytes   = 4 << 20
	sendTimeout     = 100
	queryTimeout    = 1500 * time.Millisecond
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassW      = user32.NewProc("RegisterClassW")
	procUnregisterClassW    = user32.NewProc("UnregisterClassW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procSendMessageTimeoutW = user32.NewProc("SendMessageTimeoutW")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
)

// Provider is the optional Everything file-name source.
type Provider struct {
	Options    func() settings.FileIndexOptions
	Rules      func(string) map[string]search.FileRule
	connection *connection
	querySlot  chan struct{}
	runQuery   func(context.Context, string, int) ([]model.Result, error)
}

func NewProvider(options func() settings.FileIndexOptions, changed func()) *Provider {
	return &Provider{Options: options, connection: newConnection(changed), querySlot: make(chan struct{}, 1), runQuery: query}
}

func (p *Provider) Status() ConnectionStatus { return p.connection.snapshot() }

// RememberExecutable receives the existing app discovery's resolved candidate.
func (p *Provider) RememberExecutable(path string) {
	p.connection.mu.Lock()
	if p.connection.discovered != path {
		p.connection.discovered = path
		p.connection.retryAt = time.Time{}
		p.connection.autoBlocked = false
	}
	p.connection.mu.Unlock()
}

func (p *Provider) Connect(ctx context.Context) error {
	return p.ConnectWithOptions(ctx, p.Options())
}

func (p *Provider) ConnectWithOptions(ctx context.Context, options settings.FileIndexOptions) error {
	// A notification window only proves the client exists. Verify that IPC
	// replies actually arrive before reporting a successful connection.
	_, err := p.search(ctx, "", 1, options, true)
	return err
}

func (p *Provider) Open() error {
	return p.OpenWithOptions(p.Options())
}

func (p *Provider) OpenWithOptions(options settings.FileIndexOptions) error {
	path, err := p.connection.resolve(options.EverythingPath)
	if err != nil {
		return err
	}
	return p.connection.launch(path, true)
}

func (p *Provider) ID() string { return "everything" }

func (p *Provider) Supports(q search.Query) bool {
	return p.Options != nil && p.Options().EnableEverything && (q.Scope == search.ScopeAll || q.Scope == search.ScopeFiles) && q.Text != ""
}

func (p *Provider) Search(ctx context.Context, q search.Query, limit int) ([]model.Result, error) {
	// Debounce only external I/O, leaving in-memory providers immediate.
	timer := time.NewTimer(100 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	return p.search(ctx, q.Text, limit, p.Options(), false)
}

func (p *Provider) search(ctx context.Context, text string, limit int, options settings.FileIndexOptions, force bool) ([]model.Result, error) {
	// Canceled keystrokes must leave the queue immediately, even when the
	// current native call cannot return until SendMessageTimeout expires.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case p.querySlot <- struct{}{}:
	}
	defer func() { <-p.querySlot }()
	if err := p.connection.ensure(ctx, options, force); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	queryCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var results []model.Result
	var err error
	if text == "" {
		// Connection probe: one minimal query is enough.
		results, err = p.runQuery(queryCtx, text, limit)
	} else if results, err = p.collect(queryCtx, text, options.EverythingExcludes); err == nil {
		var rules map[string]search.FileRule
		if p.Rules != nil {
			rules = p.Rules(text)
		}
		results = p.recallFiles(queryCtx, results, rules, options.EverythingExcludes, limit)
		results = rankResults(results, text, limit, rules)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		err = fmt.Errorf("%s: %w", locales.EverythingQueryTimeout(), err)
	}
	p.connection.queryFinished(options, err)
	return results, err
}

// collect gathers name-prefix matches first, then the general query, both
// filtered by the configured exclusions; rankResults orders them.
func (p *Provider) collect(ctx context.Context, text string, excludes []string) ([]model.Result, error) {
	var all []model.Result
	if prefix, ok := prefixQuery(text); ok {
		results, err := p.runQuery(ctx, queryText(prefix, excludes), prefixLimit)
		if err != nil {
			return nil, err
		}
		all = results
	}
	results, err := p.runQuery(ctx, queryText(text, excludes), candidateLimit)
	if err != nil {
		return nil, err
	}
	return append(all, results...), nil
}

// Ask the same index for explicit aliases and learned shorthand. Validate
// exact IDs so a path prefix cannot introduce unrelated or excluded files.
func (p *Provider) recallFiles(ctx context.Context, results []model.Result, rules map[string]search.FileRule, excludes []string, limit int) []model.Result {
	var ids []string
	for id, rule := range rules {
		path, ok := strings.CutPrefix(id, "file:")
		if ok && rule.Recall && !rule.Hidden && filepath.IsAbs(path) && !strings.ContainsRune(path, '"') {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return results
	}
	slices.SortFunc(ids, func(a, b string) int {
		if diff := rules[b].Bonus - rules[a].Bonus; diff != 0 {
			return diff
		}
		return strings.Compare(a, b)
	})
	var paths []string
	for _, id := range ids[:min(limit, len(ids))] {
		paths = append(paths, fmt.Sprintf("\"%s\"", strings.TrimPrefix(id, "file:")))
	}
	text := "<" + strings.Join(paths, "|") + ">"
	extra, err := p.runQuery(ctx, queryText(text, excludes), candidateLimit)
	if err != nil {
		return results
	}
	for _, result := range extra {
		if rules[strings.ToLower(result.Entry.ID)].Recall {
			results = append(results, result)
		}
	}
	return results
}

type wndClass struct {
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
}

type copyData struct {
	Tag    uintptr
	Length int32
	Data   unsafe.Pointer
}

type msg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       struct{ X, Y int32 }
	LPrivate uint32
}

type queryState struct {
	tag  uintptr
	raw  []byte
	err  error
	done bool
}

type ipcRequest struct {
	ctx   context.Context
	text  string
	limit int
	reply chan ipcReply
}

type ipcReply struct {
	raw []byte
	err error
}

// queryStates maps the persistent message window to its active query state.
var (
	queryStatesMu sync.Mutex
	queryStates   = map[uintptr]*queryState{}
	workerOnce    sync.Once
	workerCh      chan ipcRequest
	workerInitErr error
	workerTagSeq  uintptr
)

const wmWakeUp = 0x8001 // WM_APP + 1

var queryCallback = syscall.NewCallback(func(hwnd uintptr, message uint32, wParam uintptr, lParam unsafe.Pointer) uintptr {
	if message != wmCopyData {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, uintptr(lParam))
		return r
	}
	data := (*copyData)(lParam)
	queryStatesMu.Lock()
	state := queryStates[hwnd]
	queryStatesMu.Unlock()
	if state != nil && data.Tag == state.tag {
		if data.Length < 28 || data.Length > maxReplyBytes || data.Data == nil {
			state.err = errors.New(locales.EverythingReplySizeInvalid())
		} else {
			payload := unsafe.Slice((*byte)(data.Data), int(data.Length))
			state.raw = append([]byte(nil), payload...)
		}
		state.done = true
	}
	procPostMessageW.Call(hwnd, wmWakeUp, 0, 0)
	return 1
})

func ensureIPCWorker() error {
	workerOnce.Do(func() {
		workerCh = make(chan ipcRequest)
		ready := make(chan error, 1)
		go runIPCWorker(workerCh, ready)
		workerInitErr = <-ready
	})
	return workerInitErr
}

func runIPCWorker(ch <-chan ipcRequest, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className := fmt.Sprintf("FluentLauncher.Everything.%d", time.Now().UnixNano())
	classPtr, _ := windows.UTF16PtrFromString(className)
	hinstance, _, _ := procGetModuleHandleW.Call(0)
	class := wndClass{
		WndProc:   queryCallback,
		Instance:  hinstance,
		ClassName: classPtr,
	}
	if atom, _, err := procRegisterClassW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		ready <- fmt.Errorf("RegisterClassW: %v", err)
		return
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(classPtr)), hinstance)

	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(classPtr)), 0, 0,
		0, 0, 0, 0, ^uintptr(2), 0, hinstance, 0)
	if hwnd == 0 {
		ready <- fmt.Errorf("CreateWindowExW: %v", err)
		return
	}
	defer procDestroyWindow.Call(hwnd)
	ready <- nil

	everythingName, _ := windows.UTF16PtrFromString(everythingClass)

	for req := range ch {
		raw, qerr := executeIPCOnWindow(req.ctx, hwnd, everythingName, req.text, req.limit)
		req.reply <- ipcReply{raw: raw, err: qerr}
	}
}

func executeIPCOnWindow(ctx context.Context, hwnd uintptr, everythingName *uint16, text string, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	everything, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(everythingName)), 0)
	if everything == 0 {
		return nil, errors.New(locales.EverythingClientNotRunning())
	}

	workerTagSeq++
	tag := everythingTag + workerTagSeq
	state := &queryState{tag: tag}
	queryStatesMu.Lock()
	queryStates[hwnd] = state
	queryStatesMu.Unlock()
	defer func() {
		queryStatesMu.Lock()
		delete(queryStates, hwnd)
		queryStatesMu.Unlock()
	}()

	done := make(chan struct{})
	wakeDone := make(chan struct{})
	defer func() {
		close(done)
		<-wakeDone
	}()
	go func() {
		defer close(wakeDone)
		select {
		case <-ctx.Done():
			procPostMessageW.Call(hwnd, wmWakeUp, 0, 0)
		case <-done:
		}
	}()

	encoded, err := windows.UTF16FromString(text)
	if err != nil {
		return nil, err
	}
	payload := make([]byte, 20+len(encoded)*2)
	binary.LittleEndian.PutUint32(payload[0:], uint32(hwnd))
	binary.LittleEndian.PutUint32(payload[4:], uint32(tag))
	binary.LittleEndian.PutUint32(payload[16:], uint32(limit))
	for i, r := range encoded {
		binary.LittleEndian.PutUint16(payload[20+i*2:], r)
	}
	data := copyData{Tag: 2, Length: int32(len(payload)), Data: unsafe.Pointer(&payload[0])}
	var accepted uintptr
	timeout := uint32(sendTimeout)
	if deadline, ok := ctx.Deadline(); ok {
		timeout = uint32(max(1, min(int64(timeout), time.Until(deadline).Milliseconds())))
	}
	r, _, sendErr := procSendMessageTimeoutW.Call(everything, wmCopyData, hwnd,
		uintptr(unsafe.Pointer(&data)), 2, uintptr(timeout), uintptr(unsafe.Pointer(&accepted)))
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == 0 {
		if sendErr == syscall.Errno(0) {
			sendErr = windows.ERROR_TIMEOUT
		}
		return nil, fmt.Errorf("%s: %w", locales.EverythingQueryRejected(), sendErr)
	}
	if accepted == 0 {
		return nil, errors.New(locales.EverythingQueryRejected())
	}

	for !state.done {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var m msg
		got, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(got) <= 0 {
			return nil, errors.New(locales.EverythingMessageLoopExited())
		}
		if m.Message == wmWakeUp {
			continue
		}
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if state.err != nil {
		return nil, state.err
	}
	return state.raw, nil
}

func query(ctx context.Context, text string, limit int) ([]model.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ensureIPCWorker(); err != nil {
		return nil, err
	}
	reply := make(chan ipcReply, 1)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case workerCh <- ipcRequest{ctx: ctx, text: text, limit: limit, reply: reply}:
	}
	res := <-reply
	if res.err != nil {
		return nil, res.err
	}
	return parseResults(res.raw, limit)
}

func parseResults(payload []byte, limit int) ([]model.Result, error) {
	if len(payload) < 28 {
		return nil, errors.New(locales.EverythingResultHeaderIncomplete())
	}
	count := int(int32(binary.LittleEndian.Uint32(payload[20:])))
	if count < 0 || count > limit || 28+count*12 > len(payload) {
		return nil, errors.New(locales.EverythingResultCountInvalid())
	}
	results := make([]model.Result, 0, count)
	for i := 0; i < count; i++ {
		pos := 28 + i*12
		flags := binary.LittleEndian.Uint32(payload[pos:])
		name, err := readText(payload, int(int32(binary.LittleEndian.Uint32(payload[pos+4:]))), 28+count*12)
		if err != nil {
			return nil, err
		}
		dir, err := readText(payload, int(int32(binary.LittleEndian.Uint32(payload[pos+8:]))), 28+count*12)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(dir, name)
		if !filepath.IsAbs(path) {
			continue
		}
		kind := model.File
		if flags&1 != 0 {
			kind = model.Directory
		}
		results = append(results, model.Result{Entry: model.Entry{
			ID:           "file:" + strings.ToUpper(path),
			Title:        name,
			Subtitle:     path,
			LaunchTarget: path,
			Kind:         kind,
			SourceID:     "everything",
			IconPath:     path,
		}, Score: otherScore})
	}
	return results, nil
}

func readText(data []byte, offset, minimum int) (string, error) {
	if offset < minimum || offset%2 != 0 || offset >= len(data) {
		return "", errors.New(locales.EverythingStringOffsetInvalid())
	}
	for end := offset; end+1 < len(data); end += 2 {
		if data[end] == 0 && data[end+1] == 0 {
			return windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&data[offset])), (end-offset)/2)), nil
		}
	}
	return "", errors.New(locales.EverythingStringNotTerminated())
}
