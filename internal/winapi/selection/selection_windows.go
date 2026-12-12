//go:build windows

// Package selection captures the foreground application's currently selected
// text by temporarily triggering Ctrl+C and restoring the original clipboard.
package selection

import (
	"context"
	"errors"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	procGetAsyncKeyState   = user32.NewProc("GetAsyncKeyState")
	procSendInput          = user32.NewProc("SendInput")
	procGetClipboardSeqNum = user32.NewProc("GetClipboardSequenceNumber")
)

const (
	inputKeyboard   = 1
	keyeventfKeyUp  = 0x0002
	vkControl       = 0x11
	vkMenu          = 0x12 // Alt
	vkShift         = 0x10
	vkLWin          = 0x5B
	vkRWin          = 0x5C
	vkKeyC          = 0x43
)

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// inputStruct matches the 40-byte Windows INPUT union layout on amd64.
type inputStruct struct {
	typ uint32
	_   uint32
	ki  keybdInput
	_   [8]byte
}

// Clipboard abstracts text clipboard access so tests can verify backup/restore behavior.
type Clipboard interface {
	ReadText() string
	WriteText(string)
}

const maxClipboardBackupBytes = 1 << 20

// Capture tries Windows UI Automation first (fast, zero clipboard disruption),
// falling back to Ctrl+C with previous text clipboard restoration.
func Capture(ctx context.Context, clip Clipboard) (string, error) {
	if clip == nil {
		return "", errors.New("clipboard is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if text, ok := captureViaUIA(); ok && strings.TrimSpace(text) != "" {
		return text, nil
	}
	return captureWith(ctx, clip, waitModifiersReleased, clipboardSeq, sendCtrlC)
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func captureWith(
	ctx context.Context,
	clip Clipboard,
	waitMods func(context.Context),
	seqFn func() uint32,
	triggerCopy func() error,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	previous := clip.ReadText()
	if len(previous) > maxClipboardBackupBytes {
		previous = ""
	}
	beforeSeq := seqFn()

	waitMods(ctx)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := triggerCopy(); err != nil {
		return "", err
	}

	deadline := time.Now().Add(280 * time.Millisecond)
	changed := false
	step := 2 * time.Millisecond
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if seqFn() != beforeSeq {
			changed = true
			break
		}
		if err := sleepWithContext(ctx, step); err != nil {
			return "", err
		}
		if step < 8*time.Millisecond {
			step *= 2
		}
	}

	if !changed {
		return "", nil
	}
	selected := clip.ReadText()
	if selected == "" {
		// Brief settle retry only for slow Electron/Chromium delayed clipboard writers.
		if err := sleepWithContext(ctx, 15*time.Millisecond); err != nil {
			return "", err
		}
		selected = clip.ReadText()
	}

	// Restore previous text clipboard without disturbing the returned selection.
	if previous != "" && previous != selected {
		clip.WriteText(previous)
	}
	return selected, nil
}

func waitModifiersReleased(ctx context.Context) {
	keys := []int{vkMenu, vkShift, vkLWin, vkRWin, vkControl}
	deadline := time.Now().Add(350 * time.Millisecond)
	step := 3 * time.Millisecond
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return
		}
		anyDown := false
		for _, vk := range keys {
			r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
			if r&0x8000 != 0 {
				anyDown = true
				break
			}
		}
		if !anyDown {
			return
		}
		if sleepWithContext(ctx, step) != nil {
			return
		}
		if step < 10*time.Millisecond {
			step += 2 * time.Millisecond
		}
	}
}

func clipboardSeq() uint32 {
	r, _, _ := procGetClipboardSeqNum.Call()
	return uint32(r)
}

func sendCtrlC() error {
	inputs := [4]inputStruct{
		{typ: inputKeyboard, ki: keybdInput{wVk: vkControl}},
		{typ: inputKeyboard, ki: keybdInput{wVk: vkKeyC}},
		{typ: inputKeyboard, ki: keybdInput{wVk: vkKeyC, dwFlags: keyeventfKeyUp}},
		{typ: inputKeyboard, ki: keybdInput{wVk: vkControl, dwFlags: keyeventfKeyUp}},
	}
	sent, _, err := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
	if sent == 0 {
		return err
	}
	return nil
}
