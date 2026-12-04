//go:build windows

package apps

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// An app of the shell's Applications folder is a shortcut item, and the item
// knows the program and arguments that shortcut starts. Reading them lets the
// launcher start a desktop app itself, instead of passing the item to the
// shell, which would make the app a child of the launcher. Packaged apps have
// no link target: the shell activates them, and does so outside the launcher's
// process tree already.

var (
	ole32                           = windows.NewLazySystemDLL("ole32.dll")
	procCoInitializeEx              = ole32.NewProc("CoInitializeEx")
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")

	iidShellItem2 = windows.GUID{Data1: 0x7e9fb0d3, Data2: 0x919f, Data3: 0x4307,
		Data4: [8]byte{0xab, 0x2e, 0x9b, 0x18, 0x60, 0x31, 0x0c, 0x93}}

	pkeyLinkTargetParsingPath = propertyKey{
		Format: windows.GUID{Data1: 0xb9b4b3fc, Data2: 0x2b51, Data3: 0x4a42,
			Data4: [8]byte{0xb5, 0xd8, 0x32, 0x41, 0x46, 0xaf, 0xcf, 0x25}},
		ID: 2,
	}
	pkeyLinkArguments = propertyKey{
		Format: windows.GUID{Data1: 0x436f2667, Data2: 0x14e2, Data3: 0x4feb,
			Data4: [8]byte{0xb3, 0x0a, 0x14, 0x6c, 0x53, 0xb5, 0xb6, 0x74}},
		ID: 100,
	}
)

// propertyKey is a shell property key: a format ID and a property number.
type propertyKey struct {
	Format windows.GUID
	ID     uint32
}

const (
	coinitApartmentThreaded = 0x2
	rpcEChangedMode         = 0x80010106
	si2GetString            = 17 // IShellItem2::GetString
	vtRelease               = 2  // IUnknown::Release
)

// shellItemLink reads the target and arguments of the shortcut a shell item
// stands for. A packaged app, a folder or a document has no link target, and
// ok is false.
func shellItemLink(path string) (target, arguments string, ok bool) {
	// COM state belongs to the OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if code := int32(hr); code < 0 {
		if uint32(code) != rpcEChangedMode {
			return "", "", false
		}
		// Another apartment already initialized this thread, which is enough.
	} else {
		defer windows.CoUninitialize() // S_FALSE owes a CoUninitialize too
	}
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", "", false
	}
	var item unsafe.Pointer
	r, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(pathPtr)), 0,
		uintptr(unsafe.Pointer(&iidShellItem2)), uintptr(unsafe.Pointer(&item)))
	if hresultFailed(r) || item == nil {
		return "", "", false
	}
	defer comCall(item, vtRelease)
	target, ok = itemProperty(item, &pkeyLinkTargetParsingPath)
	if !ok {
		return "", "", false
	}
	arguments, _ = itemProperty(item, &pkeyLinkArguments)
	return target, arguments, true
}

// itemProperty reads one string property of a shell item.
func itemProperty(item unsafe.Pointer, key *propertyKey) (string, bool) {
	var value *uint16
	hr := comCall(item, si2GetString, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&value)))
	if hresultFailed(hr) || value == nil {
		return "", false
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(value))
	return windows.UTF16PtrToString(value), true
}

// comCall invokes the COM virtual method at index of object.
func comCall(object unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtable := *(*unsafe.Pointer)(object)
	method := *(*uintptr)(unsafe.Add(vtable, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	call := append([]uintptr{uintptr(object)}, args...)
	r, _, _ := syscall.SyscallN(method, call...)
	return r
}

func hresultFailed(hr uintptr) bool { return int32(uint32(hr)) < 0 }