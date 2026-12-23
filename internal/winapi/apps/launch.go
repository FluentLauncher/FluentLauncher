//go:build windows

package apps

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/winapi/windowlist"
	"fluentlauncher/locales"
)

var (
	shell32            = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteEx = shell32.NewProc("ShellExecuteExW")
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	swHide                = 0
	swShowNormal          = 1
)

type shellExecuteInfo struct {
	CbSize       uint32
	FMask        uint32
	Hwnd         uintptr
	LpVerb       *uint16
	LpFile       *uint16
	LpParameters *uint16
	LpDirectory  *uint16
	NShow        int32
	HInstApp     uintptr
	LpIDList     uintptr
	LpClass      *uint16
	HkeyClass    uintptr
	DwHotKey     uint32
	HIcon        uintptr
	HProcess     uintptr
}

// Launch opens an entry with the requested action.
func Launch(ctx context.Context, entry model.Entry, action model.EntryAction) model.Outcome {
	if err := ctx.Err(); err != nil {
		return model.Outcome{Error: err.Error()}
	}
	if entry.Kind == model.Window {
		return windowlist.Activate(entry.LaunchTarget)
	}
	switch entry.Kind {
	case model.Plugin, model.Calculation, model.Command, model.Workspace:
		return model.Outcome{Error: locales.LaunchActionHandledBySource()}
	}
	if action == model.OpenLocation {
		if entry.LaunchTarget == "" || !filepath.IsAbs(entry.LaunchTarget) {
			return model.Outcome{Error: locales.LaunchNoLocalLocation()}
		}
		if info, err := os.Stat(entry.LaunchTarget); err == nil && info.IsDir() {
			if err := mygo.Shell.OpenPath(entry.LaunchTarget); err != nil {
				return model.Outcome{Error: err.Error()}
			}
			return model.Outcome{Succeeded: true}
		}
		mygo.Shell.ShowItemInFolder(entry.LaunchTarget)
		return model.Outcome{Succeeded: true}
	}
	if action == model.CopyPath || action == model.CopyText || entry.Kind == model.Calculation {
		return model.Outcome{Error: locales.LaunchActionHandledBySource()}
	}
	runAs := action == model.RunAsAdministrator || (action == model.Open && entry.RunElevated)
	if runAs && !model.CanRunElevated(entry) {
		return model.Outcome{Error: locales.LaunchRunAsAppsOnly()}
	}
	// A program of its own starts under the shell's process, the way the
	// desktop starts it, instead of as a child of the launcher.
	if !runAs {
		if program, arguments, directory, ok := directProgram(entry); ok {
			err := StartDetached(program, arguments, directory, false)
			if err == nil {
				return model.Outcome{Succeeded: true}
			}
			// Only the shell can put a program that demands elevation behind
			// a UAC prompt: its "runas" verb.
			if !errors.Is(err, windows.ERROR_ELEVATION_REQUIRED) {
				return model.Outcome{Error: err.Error()}
			}
		}
	}
	if entry.Kind == model.URL {
		if err := mygo.Shell.OpenExternal(entry.LaunchTarget); err != nil {
			return model.Outcome{Error: err.Error()}
		}
		return model.Outcome{Succeeded: true}
	}
	if entry.Kind == model.Setting {
		// A settings page is a protocol URI that the shell's "open" verb hands
		// to its handler; a control panel applet or tool is a program that
		// needs ShellExecuteEx so that it receives its arguments.
		if entry.Arguments == "" {
			if err := mygo.Shell.OpenExternal(entry.LaunchTarget); err != nil {
				return model.Outcome{Error: err.Error()}
			}
			return model.Outcome{Succeeded: true}
		}
		return shellExecute(entry.LaunchTarget, entry.Arguments, entry.WorkingDir, false)
	}
	if entry.Arguments == "" && entry.WorkingDir == "" && !runAs {
		if entry.AppID != "" {
			if err := mygo.Shell.LaunchApp(mygo.InstalledApp{Name: entry.Title, ID: entry.AppID, Path: entry.IconPath}); err != nil {
				return model.Outcome{Error: err.Error()}
			}
			return model.Outcome{Succeeded: true}
		}
		if err := mygo.Shell.OpenPath(entry.LaunchTarget); err != nil {
			return model.Outcome{Error: err.Error()}
		}
		return model.Outcome{Succeeded: true}
	}
	return shellExecute(entry.LaunchTarget, entry.Arguments, entry.WorkingDir, runAs)
}

func shellExecute(file, arguments, directory string, runAs bool) model.Outcome {
	verb := "open"
	if runAs {
		verb = "runas"
	}
	verbPtr, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return model.Outcome{Error: err.Error()}
	}
	filePtr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return model.Outcome{Error: err.Error()}
	}
	var argsPtr, dirPtr *uint16
	if arguments != "" {
		argsPtr, err = windows.UTF16PtrFromString(arguments)
		if err != nil {
			return model.Outcome{Error: err.Error()}
		}
	}
	if directory != "" {
		dirPtr, err = windows.UTF16PtrFromString(directory)
		if err != nil {
			return model.Outcome{Error: err.Error()}
		}
	}
	info := shellExecuteInfo{
		CbSize:       uint32(unsafe.Sizeof(shellExecuteInfo{})),
		FMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		LpVerb:       verbPtr,
		LpFile:       filePtr,
		LpParameters: argsPtr,
		LpDirectory:  dirPtr,
		NShow:        swShowNormal,
	}
	r, _, callErr := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && errno == 1223 {
			return model.Outcome{Canceled: true, Error: locales.LaunchUACCanceled()}
		}
		if callErr != nil && callErr != syscall.Errno(0) {
			return model.Outcome{Error: callErr.Error()}
		}
		return model.Outcome{Error: locales.LaunchShellExecuteFailed(windows.GetLastError())}
	}
	if info.HProcess != 0 {
		windows.CloseHandle(windows.Handle(info.HProcess))
	}
	return model.Outcome{Succeeded: true}
}

// ErrUACCanceled is returned by RunElevatedAndWait when the user declines
// the UAC prompt. It is not localized: callers say locales.LaunchUACCanceled.
var ErrUACCanceled = errors.New("UAC prompt canceled")

// RunElevatedAndWait runs a hidden program as administrator, behind a UAC
// prompt, and waits for it to exit. A nonzero exit code is an error.
func RunElevatedAndWait(ctx context.Context, file, arguments string) error {
	verb, _ := windows.UTF16PtrFromString("runas")
	filePtr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	argsPtr, err := windows.UTF16PtrFromString(arguments)
	if err != nil {
		return err
	}
	dirPtr, err := windows.UTF16PtrFromString(filepath.Dir(file))
	if err != nil {
		return err
	}
	info := shellExecuteInfo{
		CbSize:       uint32(unsafe.Sizeof(shellExecuteInfo{})),
		FMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		LpVerb:       verb,
		LpFile:       filePtr,
		LpParameters: argsPtr,
		LpDirectory:  dirPtr,
		NShow:        swHide,
	}
	r, _, callErr := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && errno == windows.ERROR_CANCELLED {
			return ErrUACCanceled
		}
		if callErr != nil && callErr != syscall.Errno(0) {
			return callErr
		}
		return errors.New(locales.LaunchShellExecuteFailed(windows.GetLastError()))
	}
	if info.HProcess == 0 {
		return nil
	}
	process := windows.Handle(info.HProcess)
	defer windows.CloseHandle(process)
	for {
		event, err := windows.WaitForSingleObject(process, 100)
		if err != nil {
			return err
		}
		if event == windows.WAIT_OBJECT_0 {
			break
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	var code uint32
	if err := windows.GetExitCodeProcess(process, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("%s %s: exit code %d", filepath.Base(file), arguments, code)
	}
	return nil
}
