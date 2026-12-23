//go:build windows

package apps

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/winapi/shortcut"
)

// Programs the shell starts are children of the process that asked it to: a
// launcher's children in Task Manager, killed with the launcher's tree and
// kept out of the shell's own bookkeeping. Windows gives a program started
// from the desktop or the Start menu the shell's process as its parent, so a
// launch that knows its program starts it the same way: CreateProcess with
// explorer.exe as the parent, outside any job that holds the launcher.

const appsFolderPrefix = `shell:appsFolder\`

// directProgram reports the program, arguments and working directory a launch
// can start without the shell. ok is false for what the shell must handle: a
// protocol or document, a packaged app, or a shortcut without a program.
func directProgram(entry model.Entry) (program, arguments, directory string, ok bool) {
	switch entry.Kind {
	case model.Application, model.File, model.Setting:
	default:
		return "", "", "", false
	}
	target := entry.LaunchTarget
	if target == "" {
		return "", "", "", false
	}
	if len(target) > len(appsFolderPrefix) && strings.EqualFold(target[:len(appsFolderPrefix)], appsFolderPrefix) {
		link, linkArguments, ok := shellItemLink(target)
		if !ok {
			return "", "", "", false
		}
		if program, ok = programPath(link); !ok {
			return "", "", "", false
		}
		if entry.Arguments != "" {
			return program, entry.Arguments, entry.WorkingDir, true
		}
		return program, linkArguments, entry.WorkingDir, true
	}
	if strings.EqualFold(filepath.Ext(target), ".lnk") {
		link, ok := shortcut.Resolve(target)
		if !ok {
			return "", "", "", false
		}
		if program, ok = programPath(link.Path); !ok {
			return "", "", "", false
		}
		arguments, directory = link.Arguments, link.WorkingDirectory
		if entry.Arguments != "" {
			arguments = entry.Arguments
		}
		if entry.WorkingDir != "" {
			directory = entry.WorkingDir
		}
		return program, arguments, directory, true
	}
	if program, ok = programPath(target); !ok {
		return "", "", "", false
	}
	return program, entry.Arguments, entry.WorkingDir, true
}

// programPath reports path when it names an executable file.
func programPath(path string) (string, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".com":
	default:
		return "", false
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return "", false
	}
	return path, true
}

// StartDetached starts program under the shell's process, with arguments and
// a working directory of its own; an empty directory is the program's.
func StartDetached(program, arguments, directory string, hidden bool) error {
	if directory == "" {
		directory = filepath.Dir(program)
	}
	programPtr, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return err
	}
	commandLine := windows.EscapeArg(program)
	if arguments != "" {
		commandLine += " " + arguments
	}
	commandLinePtr, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return err
	}
	directoryPtr, err := windows.UTF16PtrFromString(directory)
	if err != nil {
		return err
	}
	var attributes *windows.ProcThreadAttributeListContainer
	if parent, err := shellProcess(); err == nil {
		defer windows.CloseHandle(parent)
		if list, err := windows.NewProcThreadAttributeList(1); err == nil {
			defer list.Delete()
			if err := list.Update(windows.PROC_THREAD_ATTRIBUTE_PARENT_PROCESS,
				unsafe.Pointer(&parent), unsafe.Sizeof(parent)); err == nil {
				attributes = list
			}
		}
	}
	startup := windows.StartupInfoEx{StartupInfo: windows.StartupInfo{
		Flags:      windows.STARTF_USESHOWWINDOW,
		ShowWindow: windows.SW_SHOWNORMAL,
	}}
	if hidden {
		startup.ShowWindow = windows.SW_HIDE
	}
	flags := uint32(0)
	if attributes != nil {
		startup.ProcThreadAttributeList = attributes.List()
		startup.Cb = uint32(unsafe.Sizeof(windows.StartupInfoEx{}))
		flags |= windows.EXTENDED_STARTUPINFO_PRESENT
	} else {
		startup.Cb = uint32(unsafe.Sizeof(windows.StartupInfo{}))
	}
	// A job the launcher was started in, a terminal's or a shell's, must not
	// take the program down with it. A console program needs a console of its
	// own: it would try to share the one the launcher was started with, and
	// fail to start under another parent. The shell gives it one too.
	create := func(flags uint32) (*windows.ProcessInformation, error) {
		process := new(windows.ProcessInformation)
		err := windows.CreateProcess(programPtr, commandLinePtr, nil, nil, false, flags|windows.CREATE_NEW_CONSOLE, nil, directoryPtr, &startup.StartupInfo, process)
		return process, err
	}
	process, err := create(flags | windows.CREATE_BREAKAWAY_FROM_JOB)
	if err != nil && errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		// The job does not allow breakaway, or the program itself denies the
		// launch: without the flag the first is no obstacle.
		process, err = create(flags)
	}
	if err != nil {
		return err
	}
	windows.CloseHandle(process.Thread)
	windows.CloseHandle(process.Process)
	return nil
}

// shellProcess opens explorer.exe, the parent Windows gives a program it
// starts from the desktop or the Start menu.
func shellProcess() (windows.Handle, error) {
	window := windows.GetShellWindow()
	if window == 0 {
		return 0, errors.New("no shell window")
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(window, &pid); err != nil || pid == 0 {
		return 0, errors.New("no shell process")
	}
	return windows.OpenProcess(windows.PROCESS_CREATE_PROCESS, false, pid)
}
