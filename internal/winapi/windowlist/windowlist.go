//go:build windows

// Package windowlist enumerates switchable top-level windows.
package windowlist

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/locales"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	dwmapi                       = windows.NewLazySystemDLL("dwmapi.dll")
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	shcore                       = windows.NewLazySystemDLL("shcore.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetLastInputInfo         = user32.NewProc("GetLastInputInfo")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsWindow                 = user32.NewProc("IsWindow")
	procIsIconic                 = user32.NewProc("IsIconic")
	procShowWindow               = user32.NewProc("ShowWindow")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procGetWindow                = user32.NewProc("GetWindow")
	procGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
	procDwmGetWindowAttribute    = dwmapi.NewProc("DwmGetWindowAttribute")
	procGetDpiForMonitor         = shcore.NewProc("GetDpiForMonitor")
)

const (
	gwOwner        = 4
	gwlExStyle     = ^uintptr(19) // -20
	wsExToolWin    = 0x00000080
	wsExNoActivate = 0x08000000
	dwmwaCloaked   = 14
	swRestore      = 9
	swShow         = 5
)

// enumState is the per-call state the shared enumeration callback reads
// through EnumWindows' lParam, so a List call registers no callback of its
// own: the runtime's callback table is capped (2000 slots, never recycled)
// and a NewCallback per keystroke would exhaust it.
type enumState struct {
	ctx      context.Context
	self     uint32
	entries  []model.Entry
	pidPaths map[uint32]string
	pathBuf  [1024]uint16
}

var enumCallback = syscall.NewCallback(func(hwnd uintptr, lparam unsafe.Pointer) uintptr {
	state := (*enumState)(lparam)
	if state.ctx.Err() != nil {
		return 0
	}
	title, pid, ok := switchable(hwnd, state.self)
	if !ok {
		return 1
	}
	exe, cached := state.pidPaths[pid]
	if !cached {
		exe = processPath(pid, state.pathBuf[:])
		state.pidPaths[pid] = exe
	}
	subtitle := locales.WinWindowSubtitle()
	var aliases []string
	if exe != "" {
		name := filepath.Base(exe)
		name = name[:len(name)-len(filepath.Ext(name))]
		subtitle = locales.WinSwitchToWindow(name)
		if name != "" {
			aliases = []string{name}
		}
	}
	state.entries = append(state.entries, model.Entry{
		ID:           fmt.Sprintf("window:%d", hwnd),
		Title:        title,
		Subtitle:     subtitle,
		LaunchTarget: strconv.FormatUint(uint64(hwnd), 10),
		Kind:         model.Window,
		SourceID:     "windows",
		IconPath:     exe,
		Aliases:      aliases,
	})
	return 1
})

// List returns visible, non-tool, non-cloaked windows owned by other
// processes. It enumerates once per call; callers do not poll.
func List(ctx context.Context) ([]model.Entry, error) {
	state := &enumState{
		ctx:      ctx,
		self:     windows.GetCurrentProcessId(),
		entries:  make([]model.Entry, 0, 32),
		pidPaths: make(map[uint32]string, 16),
	}
	r, _, err := procEnumWindows.Call(enumCallback, uintptr(unsafe.Pointer(state)))
	if r == 0 && err != nil && err != syscall.Errno(0) {
		return state.entries, err
	}
	return state.entries, nil
}

// RecentDesktopInput checks a native gesture reported by a trusted plugin.
// The taskbar widget is a child window and the floating widget is non-activating,
// so the foreground process can be Explorer or the previously focused app.
func RecentDesktopInput(hwnd uintptr, pid uint32) bool {
	if hwnd == 0 || pid == 0 || !boolCall(procIsWindowVisible, hwnd) {
		return false
	}
	var owner uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(hwnd), &owner); err != nil || owner != pid {
		return false
	}
	var last struct{ Size, Tick uint32 }
	last.Size = uint32(unsafe.Sizeof(last))
	if !boolCall(procGetLastInputInfo, uintptr(unsafe.Pointer(&last))) {
		return false
	}
	// GetLastInputInfo returns a wrapping 32-bit tick count.
	elapsed := uint32(windows.DurationSinceBoot().Milliseconds()) - last.Tick
	return elapsed <= uint32((2 * time.Second).Milliseconds())
}

func switchable(hwnd uintptr, self uint32) (string, uint32, bool) {
	if !boolCall(procIsWindowVisible, hwnd) {
		return "", 0, false
	}
	if owner, _, _ := procGetWindow.Call(hwnd, gwOwner); owner != 0 {
		return "", 0, false
	}
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	if style&(wsExToolWin|wsExNoActivate) != 0 {
		return "", 0, false
	}
	if isDesktopShellWindow(hwnd) {
		return "", 0, false
	}
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return "", 0, false
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == self {
		return "", 0, false
	}
	var cloaked int32
	if r, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaCloaked,
		uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked)); r == 0 && cloaked != 0 {
		return "", 0, false
	}
	n := int(length)
	buffer := make([]uint16, n+1)
	if r, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(n+1)); r == 0 {
		return "", 0, false
	}
	title := windows.UTF16ToString(buffer)
	if title == "" {
		return "", 0, false
	}
	return title, pid, true
}

func processPath(pid uint32, buffer []uint16) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buffer[:size])
}

// Activate restores and foregrounds a window, or explains why Windows
// refused the foreground switch.
func Activate(handleText string) model.Outcome {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	value, err := strconv.ParseUint(handleText, 10, 64)
	if err != nil || value == 0 || !boolCall(procIsWindow, uintptr(value)) {
		return model.Outcome{Error: locales.WinClosedError()}
	}
	hwnd := uintptr(value)
	if boolCall(procIsIconic, hwnd) {
		procShowWindow.Call(hwnd, swRestore)
	}
	if boolCall(procSetForegroundWindow, hwnd) {
		return model.Outcome{Succeeded: true}
	}
	foreground, _, _ := procGetForegroundWindow.Call()
	var ignored uint32
	foregroundThread, _, _ := procGetWindowThreadProcessID.Call(foreground, uintptr(unsafe.Pointer(&ignored)))
	current, _, _ := procGetCurrentThreadId.Call()
	if foregroundThread != 0 && foregroundThread != current &&
		boolCall(procAttachThreadInput, current, foregroundThread, 1) {
		ok := boolCall(procSetForegroundWindow, hwnd)
		procAttachThreadInput.Call(current, foregroundThread, 0)
		if ok {
			return model.Outcome{Succeeded: true}
		}
	}
	procShowWindow.Call(hwnd, swShow)
	procBringWindowToTop.Call(hwnd)
	now, _, _ := procGetForegroundWindow.Call()
	if now == hwnd {
		return model.Outcome{Succeeded: true}
	}
	return model.Outcome{Error: locales.WinForegroundDenied()}
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

type monitorInfoEx struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
	SzDevice  [32]uint16
}

// ForegroundMonitor identifies the monitor hosting the current foreground
// window (ignoring windows owned by this process). It returns the monitor
// handle, device name (e.g. \\.\DISPLAY1) and center coordinates in DIPs.
func ForegroundMonitor() (hmon uintptr, device string, centerDIPX, centerDIPY int, ok bool) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 || !boolCall(procIsWindow, hwnd) {
		return 0, "", 0, 0, false
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == windows.GetCurrentProcessId() {
		return 0, "", 0, 0, false
	}
	const monitorDefaultToNearest = 2
	hmon, _, _ = procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if hmon == 0 {
		return 0, "", 0, 0, false
	}
	var info monitorInfoEx
	info.CbSize = uint32(unsafe.Sizeof(info))
	if r, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&info))); r == 0 {
		return hmon, "", 0, 0, false
	}
	scale := 1.0
	var dx, dy uint32
	if r, _, _ := procGetDpiForMonitor.Call(hmon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); r == 0 && dx > 0 {
		scale = float64(dx) / 96.0
	}
	cx := float64(info.RcMonitor.Left+info.RcMonitor.Right) / 2.0 / scale
	cy := float64(info.RcMonitor.Top+info.RcMonitor.Bottom) / 2.0 / scale
	return hmon, windows.UTF16ToString(info.SzDevice[:]), int(cx), int(cy), true
}

func isDesktopShellWindow(hwnd uintptr) bool {
	var buf [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	switch windows.UTF16ToString(buf[:n]) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return true
	}
	return false
}

func boolCall(proc *windows.LazyProc, args ...uintptr) bool {
	r, _, _ := proc.Call(args...)
	return r != 0
}
