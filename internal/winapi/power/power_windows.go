//go:build windows

// Package power executes native Windows power and quick system commands.
package power

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	powrprof = windows.NewLazySystemDLL("powrprof.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")

	procLockWorkStation   = user32.NewProc("LockWorkStation")
	procExitWindowsEx     = user32.NewProc("ExitWindowsEx")
	procSendMessageTOW    = user32.NewProc("SendMessageTimeoutW")
	procSetSuspendState   = powrprof.NewProc("SetSuspendState")
	procSHEmptyRecycleBin = shell32.NewProc("SHEmptyRecycleBinW")
)

const (
	ewxLogoff          = 0x00000000
	ewxShutdown        = 0x00000001
	ewxReboot          = 0x00000002
	ewxPowerOff        = 0x00000008
	shtdnReasonPlanned = 0x80000000

	hwndBroadcast   = 0xFFFF
	wmSysCommand    = 0x0112
	wmSettingChange = 0x001A
	scMonitorPower  = 0xF170
	smtoAbortIfHung = 0x0002

	sherbNoConfirmation = 0x00000001
	sherbNoProgressUI   = 0x00000002
	sherbNoSound        = 0x00000004
)

// Lock immediately locks the Windows workstation.
func Lock() error {
	r, _, err := procLockWorkStation.Call()
	if r == 0 {
		return err
	}
	return nil
}

// Sleep puts the machine into low-power suspend mode.
func Sleep() error {
	_ = enableShutdownPrivilege()
	r, _, err := procSetSuspendState.Call(0, 0, 0)
	if r == 0 {
		return err
	}
	return nil
}

// Hibernate saves RAM to disk and powers off the machine.
func Hibernate() error {
	_ = enableShutdownPrivilege()
	r, _, err := procSetSuspendState.Call(1, 0, 0)
	if r == 0 {
		return err
	}
	return nil
}

// Restart reboots Windows cleanly after enabling SeShutdownPrivilege.
func Restart() error {
	if err := enableShutdownPrivilege(); err != nil {
		return err
	}
	r, _, err := procExitWindowsEx.Call(ewxReboot, shtdnReasonPlanned)
	if r == 0 {
		return err
	}
	return nil
}

// Shutdown powers off Windows cleanly after enabling SeShutdownPrivilege.
func Shutdown() error {
	if err := enableShutdownPrivilege(); err != nil {
		return err
	}
	r, _, err := procExitWindowsEx.Call(ewxShutdown|ewxPowerOff, shtdnReasonPlanned)
	if r == 0 {
		return err
	}
	return nil
}

// SignOut logs off the current Windows user session.
func SignOut() error {
	r, _, err := procExitWindowsEx.Call(ewxLogoff, 0)
	if r == 0 {
		return err
	}
	return nil
}

// TurnOffDisplay puts monitors into power-saving off state after a brief pause
// so releasing the Enter key does not immediately wake the display.
func TurnOffDisplay() error {
	time.Sleep(350 * time.Millisecond)
	var result uintptr
	r, _, err := procSendMessageTOW.Call(
		hwndBroadcast,
		wmSysCommand,
		scMonitorPower,
		2,
		smtoAbortIfHung,
		2000,
		uintptr(unsafe.Pointer(&result)),
	)
	if r == 0 && err != nil && !errors.Is(err, windows.ERROR_SUCCESS) {
		return err
	}
	return nil
}

// EmptyRecycleBin permanently clears the Windows Recycle Bin across all drives.
func EmptyRecycleBin() error {
	hr, _, _ := procSHEmptyRecycleBin.Call(
		0,
		0,
		sherbNoConfirmation|sherbNoProgressUI|sherbNoSound,
	)
	// E_UNEXPECTED (0x8000FFFF) is returned by Windows when the bin is already empty.
	if int32(hr) < 0 && uint32(hr) != 0x8000FFFF {
		return fmt.Errorf("HRESULT 0x%08x", uint32(hr))
	}
	return nil
}

// OpenRecycleBin opens the Windows Recycle Bin in File Explorer.
func OpenRecycleBin() error {
	return exec.Command("explorer.exe", "shell:RecycleBinFolder").Start()
}

// FlushDNS runs ipconfig /flushdns silently without flashing a console window.
func FlushDNS() error {
	cmd := exec.Command("ipconfig.exe", "/flushdns")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, string(out))
	}
	return nil
}

// ToggleWindowsTheme flips Windows AppsUseLightTheme and SystemUsesLightTheme
// and broadcasts ImmersiveColorSet so the desktop and launcher update at once.
// Returns true if the resulting mode is dark.
func ToggleWindowsTheme() (bool, error) {
	const keyPath = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()

	cur, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		cur = 1
	}
	nextLight := uint32(1)
	if cur != 0 {
		nextLight = 0
	}
	if err := k.SetDWordValue("AppsUseLightTheme", nextLight); err != nil {
		return false, err
	}
	_ = k.SetDWordValue("SystemUsesLightTheme", nextLight)

	param, err := windows.UTF16PtrFromString("ImmersiveColorSet")
	if err == nil {
		var result uintptr
		_, _, _ = procSendMessageTOW.Call(
			hwndBroadcast,
			wmSettingChange,
			0,
			uintptr(unsafe.Pointer(param)),
			smtoAbortIfHung,
			2000,
			uintptr(unsafe.Pointer(&result)),
		)
	}
	return nextLight == 0, nil
}

func enableShutdownPrivilege() error {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()

	privName, err := windows.UTF16PtrFromString("SeShutdownPrivilege")
	if err != nil {
		return err
	}
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, privName, &luid); err != nil {
		return err
	}
	tp := windows.Tokenprivileges{
		PrivilegeCount: 1,
		Privileges: [1]windows.LUIDAndAttributes{{
			Luid:       luid,
			Attributes: windows.SE_PRIVILEGE_ENABLED,
		}},
	}
	return windows.AdjustTokenPrivileges(token, false, &tp, 0, nil, nil)
}
