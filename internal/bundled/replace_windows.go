//go:build windows

package bundled

import "golang.org/x/sys/windows"

func replaceFile(source, destination string) error {
	srcPtr, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	dstPtr, err := windows.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(srcPtr, dstPtr, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
