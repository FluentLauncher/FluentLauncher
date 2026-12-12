//go:build windows

package selection

import (
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32Sel             = windows.NewLazySystemDLL("ole32.dll")
	oleaut32Sel          = windows.NewLazySystemDLL("oleaut32.dll")
	procCoInitExSel      = ole32Sel.NewProc("CoInitializeEx")
	procCoUninitSel      = ole32Sel.NewProc("CoUninitialize")
	procCoCreateInstSel  = ole32Sel.NewProc("CoCreateInstance")
	procSysStringLenSel  = oleaut32Sel.NewProc("SysStringLen")
	procSysFreeStringSel = oleaut32Sel.NewProc("SysFreeString")

	// CLSID_CUIAutomation {ff48dba4-60ef-4201-aa87-54103eef594e}
	clsidCUIAutomation = windows.GUID{
		Data1: 0xff48dba4, Data2: 0x60ef, Data3: 0x4201,
		Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e},
	}
	// IID_IUIAutomation {30cbe57d-d9d0-452a-ab13-7ac5ac4825ee}
	iidIUIAutomation = windows.GUID{
		Data1: 0x30cbe57d, Data2: 0xd9d0, Data3: 0x452a,
		Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee},
	}
	// IID_IUIAutomationTextPattern {32eba289-3583-42c9-9c59-3b6d9a1e9b6a}
	iidIUIAutomationTextPattern = windows.GUID{
		Data1: 0x32eba289, Data2: 0x3583, Data3: 0x42c9,
		Data4: [8]byte{0x9c, 0x59, 0x3b, 0x6d, 0x9a, 0x1e, 0x9b, 0x6a},
	}
)

const (
	uiaTextPatternID  = 10014
	coinitMTASel      = 0x0
	clsctxInprocSel   = 0x1
	maxUIATextChars   = 65536
)

type uiaCOMObj struct {
	vtbl *[32]uintptr
}

func uiaCall(obj uintptr, slot int, args ...uintptr) uintptr {
	o := *(**uiaCOMObj)(unsafe.Pointer(&obj))
	var a [8]uintptr
	a[0] = obj
	copy(a[1:], args)
	r, _, _ := syscall.SyscallN(o.vtbl[slot], a[:1+len(args)]...)
	return r
}

func uiaRelease(obj uintptr) {
	if obj != 0 {
		uiaCall(obj, 2)
	}
}

// captureViaUIA reads the currently selected text from the focused control via
// IUIAutomationTextPattern without sending synthetic input or touching the clipboard.
func captureViaUIA() (string, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitExSel.Call(0, coinitMTASel)
	if hr == 0 || hr == 1 {
		defer procCoUninitSel.Call()
	}

	var uia uintptr
	hr, _, _ = procCoCreateInstSel.Call(
		uintptr(unsafe.Pointer(&clsidCUIAutomation)),
		0,
		clsctxInprocSel,
		uintptr(unsafe.Pointer(&iidIUIAutomation)),
		uintptr(unsafe.Pointer(&uia)),
	)
	if int32(hr) < 0 || uia == 0 {
		return "", false
	}
	defer uiaRelease(uia)

	// IUIAutomation::GetFocusedElement is vtable slot 8.
	var focused uintptr
	if int32(uiaCall(uia, 8, uintptr(unsafe.Pointer(&focused)))) < 0 || focused == 0 {
		return "", false
	}
	defer uiaRelease(focused)

	// IUIAutomationElement::GetCurrentPatternAs is vtable slot 17.
	var textPattern uintptr
	if int32(uiaCall(focused, 17, uiaTextPatternID, uintptr(unsafe.Pointer(&iidIUIAutomationTextPattern)), uintptr(unsafe.Pointer(&textPattern)))) < 0 || textPattern == 0 {
		return "", false
	}
	defer uiaRelease(textPattern)

	// IUIAutomationTextPattern::GetSelection is vtable slot 5.
	var ranges uintptr
	if int32(uiaCall(textPattern, 5, uintptr(unsafe.Pointer(&ranges)))) < 0 || ranges == 0 {
		return "", false
	}
	defer uiaRelease(ranges)

	// IUIAutomationTextRangeArray::get_Length is vtable slot 3; GetElement is slot 4.
	var count int32
	if int32(uiaCall(ranges, 3, uintptr(unsafe.Pointer(&count)))) < 0 || count <= 0 {
		return "", false
	}

	var b strings.Builder
	for i := int32(0); i < count && i < 16; i++ {
		var tr uintptr
		if int32(uiaCall(ranges, 4, uintptr(i), uintptr(unsafe.Pointer(&tr)))) < 0 || tr == 0 {
			continue
		}
		// IUIAutomationTextRange::GetText(maxLength, &bstr) is vtable slot 14.
		var bstr uintptr
		hr := uiaCall(tr, 14, uintptr(maxUIATextChars), uintptr(unsafe.Pointer(&bstr)))
		uiaRelease(tr)
		if int32(hr) >= 0 && bstr != 0 {
			s := bstrToString(bstr)
			procSysFreeStringSel.Call(bstr)
			if s != "" {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(s)
			}
		}
	}
	out := b.String()
	if strings.TrimSpace(out) == "" {
		return "", false
	}
	return out, true
}

func bstrToString(bstr uintptr) string {
	n, _, _ := procSysStringLenSel.Call(bstr)
	if n == 0 || n > maxUIATextChars {
		return ""
	}
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&bstr))
	u16 := unsafe.Slice((*uint16)(ptr), int(n))
	return syscall.UTF16ToString(u16)
}
