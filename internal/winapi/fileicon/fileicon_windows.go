//go:build windows

// Package fileicon extracts Windows shell icons on dedicated COM STA worker
// threads, returning NRGBA images directly without blocking the UI thread or
// encoding/decoding intermediate PNGs.
package fileicon

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32                           = windows.NewLazySystemDLL("ole32.dll")
	shell32                         = windows.NewLazySystemDLL("shell32.dll")
	gdi32                           = windows.NewLazySystemDLL("gdi32.dll")
	procCoInitializeEx              = ole32.NewProc("CoInitializeEx")
	procCoUninitialize              = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree               = ole32.NewProc("CoTaskMemFree")
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	procSHSimpleIDListFromPath      = shell32.NewProc("SHSimpleIDListFromPath")
	procSHCreateItemFromIDList      = shell32.NewProc("SHCreateItemFromIDList")
	procGetObjectW                  = gdi32.NewProc("GetObjectW")
	procDeleteObject                = gdi32.NewProc("DeleteObject")

	// {bcc18b79-ba16-442f-80c4-8a59c30c463b}
	iidIShellItemImageFactory = windows.GUID{
		Data1: 0xbcc18b79,
		Data2: 0xba16,
		Data3: 0x442f,
		Data4: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b},
	}
)

const (
	coinitApartmentThreaded = 0x2
	coinitDisableOLE1DDE    = 0x4
	siigbfIconOnly          = 0x4
	staWorkerCount          = 4
)

// dibSection matches Windows DIBSECTION layout on amd64/arm64 (104 bytes).
type dibSection struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       unsafe.Pointer
	biSize       uint32
	biWidth      int32
	biHeight     int32
	rest         [7]uint32
	dsBitfields  [3]uint32
	dshSection   uintptr
	dsOffset     uint32
}

type extractRequest struct {
	path   string
	isType bool
	size   int
	reply  chan extractReply
}

type extractReply struct {
	img *image.NRGBA
	err error
}

var (
	poolOnce sync.Once
	poolCh   chan extractRequest
)

func ensurePool() {
	poolOnce.Do(func() {
		poolCh = make(chan extractRequest, 64)
		for range staWorkerCount {
			go staWorker(poolCh)
		}
	})
}

func staWorker(ch <-chan extractRequest) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE)
	// S_OK (0) or S_FALSE (1) means we own a COM init reference to balance.
	if hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}
	for req := range ch {
		var img *image.NRGBA
		var err error
		if req.isType {
			img, err = extractTypeOnSTA(req.path, req.size)
		} else {
			img, err = extractPathOnSTA(req.path, req.size)
		}
		req.reply <- extractReply{img: img, err: err}
	}
}

// FileIcon extracts the Explorer icon for a concrete file, directory,
// executable, shortcut, or shell item (e.g. shell:AppsFolder\...) on a
// dedicated background STA thread.
func FileIcon(path string, size int) (*image.NRGBA, error) {
	if path == "" || size <= 0 {
		return nil, errors.New("fileicon: invalid arguments")
	}
	ensurePool()
	reply := make(chan extractReply, 1)
	poolCh <- extractRequest{path: path, size: size, reply: reply}
	res := <-reply
	return res.img, res.err
}

// TypeIcon extracts the Explorer icon for a file extension (e.g. ".txt" or "txt")
// without touching the filesystem, on a dedicated background STA thread.
func TypeIcon(ext string, size int) (*image.NRGBA, error) {
	ext = strings.TrimPrefix(strings.TrimSpace(ext), ".")
	if ext == "" || size <= 0 {
		return nil, errors.New("fileicon: invalid extension")
	}
	ensurePool()
	reply := make(chan extractReply, 1)
	poolCh <- extractRequest{path: ext, isType: true, size: size, reply: reply}
	res := <-reply
	return res.img, res.err
}

// FolderIcon extracts the standard Explorer folder icon for the requested pixel size.
func FolderIcon(size int) (*image.NRGBA, error) {
	dir := os.TempDir()
	if dir == "" {
		dir = `C:\`
	}
	return FileIcon(dir, size)
}

func extractPathOnSTA(path string, size int) (*image.NRGBA, error) {
	u16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var factory uintptr
	hr, _, _ := procSHCreateItemFromParsingName.Call(
		uintptr(unsafe.Pointer(u16)),
		0,
		uintptr(unsafe.Pointer(&iidIShellItemImageFactory)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if failed(hr) || factory == 0 {
		return nil, fmt.Errorf("fileicon: SHCreateItemFromParsingName(%q): 0x%x", path, uint32(hr))
	}
	defer comRelease(factory)
	return factoryIcon(factory, size, path)
}

func extractTypeOnSTA(ext string, size int) (*image.NRGBA, error) {
	virtualPath := filepath.Join(os.TempDir(), "file."+ext)
	u16, err := syscall.UTF16PtrFromString(virtualPath)
	if err != nil {
		return nil, err
	}
	pidl, _, _ := procSHSimpleIDListFromPath.Call(uintptr(unsafe.Pointer(u16)))
	if pidl == 0 {
		return nil, fmt.Errorf("fileicon: SHSimpleIDListFromPath(%q) failed", virtualPath)
	}
	defer procCoTaskMemFree.Call(pidl)

	var factory uintptr
	hr, _, _ := procSHCreateItemFromIDList.Call(
		pidl,
		uintptr(unsafe.Pointer(&iidIShellItemImageFactory)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if failed(hr) || factory == 0 {
		return nil, fmt.Errorf("fileicon: SHCreateItemFromIDList(%q): 0x%x", virtualPath, uint32(hr))
	}
	defer comRelease(factory)
	return factoryIcon(factory, size, virtualPath)
}

func factoryIcon(factory uintptr, size int, label string) (*image.NRGBA, error) {
	var hbm uintptr
	sz := uintptr(uint32(size)) | uintptr(uint32(size))<<32 // SIZE struct by value on amd64/arm64
	hr := comCall(factory, 3, sz, siigbfIconOnly, uintptr(unsafe.Pointer(&hbm)))
	if failed(hr) || hbm == 0 {
		return nil, fmt.Errorf("fileicon: GetImage(%q): 0x%x", label, uint32(hr))
	}
	defer procDeleteObject.Call(hbm)
	return imageOfDIB(hbm)
}

func imageOfDIB(hbm uintptr) (*image.NRGBA, error) {
	var ds dibSection
	r, _, _ := procGetObjectW.Call(hbm, unsafe.Sizeof(ds), uintptr(unsafe.Pointer(&ds)))
	if r == 0 || ds.bmBits == nil || ds.bmBitsPixel != 32 {
		return nil, fmt.Errorf("fileicon: unsupported bitmap (%d bits)", ds.bmBitsPixel)
	}
	w, h := int(ds.bmWidth), int(ds.bmHeight)
	if w <= 0 || h <= 0 {
		return nil, errors.New("fileicon: empty bitmap")
	}
	stride := int(ds.bmWidthBytes)
	if stride < w*4 {
		return nil, errors.New("fileicon: invalid bitmap stride")
	}
	src := unsafe.Slice((*byte)(ds.bmBits), stride*h)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := y
		if ds.biHeight > 0 { // bottom-up DIB
			row = h - 1 - y
		}
		s := src[row*stride : row*stride+w*4]
		d := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := 0; x < w*4; x += 4 {
			d[x], d[x+1], d[x+2], d[x+3] = s[x+2], s[x+1], s[x], s[x+3]
		}
	}
	return img, nil
}

func failed(hr uintptr) bool {
	return int32(hr) < 0
}

type comObject struct {
	vtbl *[16]uintptr
}

func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	o := *(**comObject)(unsafe.Pointer(&obj))
	fn := o.vtbl[slot]
	var a [8]uintptr
	a[0] = obj
	copy(a[1:], args)
	r, _, _ := syscall.SyscallN(fn, a[:1+len(args)]...)
	return r
}

func comRelease(obj uintptr) {
	if obj == 0 {
		return
	}
	comCall(obj, 2)
}
