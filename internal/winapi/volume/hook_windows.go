//go:build windows

package volume

import (
	"fmt"
	"log"
	"math"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	whMouseLL      = 14
	wmMouseWheel   = 0x020A
	wmQuit         = 0x0012
	monitorAll     = 0
	monitorNearest = 2
	dpiEffective   = 0

	// QUERY_USER_NOTIFICATION_STATE values for fullscreen apps/games.
	qunsBusy                = 2
	qunsRunningD3DFullscreen = 3
	qunsPresentationMode    = 4
)

// Edges selects the screen edges that take the wheel. Bottom is the
// default; the other edges are for the settings UI. The bit values must
// match settings.ScreenEdges: the app casts one to the other.
type Edges uint8

const (
	EdgeTop Edges = 1 << iota
	EdgeBottom
	EdgeLeft
	EdgeRight
)

// Options configures the wheel listener.
type Options struct {
	Edges        Edges
	ThicknessDIP int
	StepPercent  int
	OnChange     func(State)
}

type cachedMonitor struct {
	rc        rect
	thickness int32
}

// Controller owns the low-level mouse hook and its worker.
type Controller struct {
	hook     uintptr
	thread   uint32
	stop     chan struct{}
	stopOnce sync.Once
	ch       chan int16
	opts     Options
	ready    chan error
	monitors atomic.Pointer[[]cachedMonitor]
}

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")

	procSetWindowsHookExW           = user32.NewProc("SetWindowsHookExW")
	procCallNextHookEx              = user32.NewProc("CallNextHookEx")
	procUnhookWindowsHookEx         = user32.NewProc("UnhookWindowsHookEx")
	procGetMessageW                 = user32.NewProc("GetMessageW")
	procTranslateMessage            = user32.NewProc("TranslateMessage")
	procDispatchMessageW            = user32.NewProc("DispatchMessageW")
	procEnumDisplayMonitors         = user32.NewProc("EnumDisplayMonitors")
	procMonitorFromPoint            = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW             = user32.NewProc("GetMonitorInfoW")
	procPostThreadMessageW          = user32.NewProc("PostThreadMessageW")
	procGetCurrentThreadId          = kernel32.NewProc("GetCurrentThreadId")
	procGetDpiForMonitor            = shcore.NewProc("GetDpiForMonitor")
	procSHQueryUserNotificationState = shell32.NewProc("SHQueryUserNotificationState")

	hookDebug        = os.Getenv("FL_SPIKE_HOOK_DEBUG") == "1"
	activeController atomic.Pointer[Controller]
	sharedHookCB     = syscall.NewCallback(func(nCode int32, wParam uintptr, lParam unsafe.Pointer) uintptr {
		if c := activeController.Load(); c != nil {
			return c.hookProc(nCode, wParam, lParam)
		}
		return callNext(nCode, wParam, uintptr(lParam))
	})
	enumMonitorsCB = syscall.NewCallback(func(hmon uintptr, _ uintptr, _ unsafe.Pointer, lparam unsafe.Pointer) uintptr {
		state := (*monitorEnumState)(lparam)
		mi := monitorInfo{CbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
		if ok, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
			return 1
		}
		dpi := uint32(96)
		var dx, dy uint32
		if r, _, _ := procGetDpiForMonitor.Call(hmon, dpiEffective,
			uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); r == 0 && dx > 0 {
			dpi = dx
		}
		state.list = append(state.list, cachedMonitor{
			rc:        mi.RcMonitor,
			thickness: edgeThickness(state.thicknessDIP, dpi),
		})
		return 1
	})
)

type monitorEnumState struct {
	thicknessDIP int
	list         []cachedMonitor
}

type point struct {
	X, Y int32
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

type msllhookstruct struct {
	Pt          point
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type msg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

// Start installs the hook on a dedicated, locked OS thread. The callback
// only checks the pointer against the selected edges and queues the wheel
// delta; volume changes happen on a worker.
func Start(opts Options) (*Controller, error) {
	if opts.ThicknessDIP <= 0 {
		opts.ThicknessDIP = 4
	}
	if opts.StepPercent <= 0 {
		opts.StepPercent = StepPercent
	}
	if opts.Edges == 0 {
		opts.Edges = EdgeBottom
	}
	c := &Controller{
		stop:  make(chan struct{}),
		ch:    make(chan int16, 16),
		opts:  opts,
		ready: make(chan error, 1),
	}
	c.refreshMonitors()
	activeController.Store(c)
	go c.worker()
	go c.loop()
	if err := <-c.ready; err != nil {
		c.Stop()
		return nil, err
	}
	return c, nil
}

func (c *Controller) refreshMonitors() {
	state := monitorEnumState{thicknessDIP: c.opts.ThicknessDIP}
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, enumMonitorsCB, uintptr(unsafe.Pointer(&state)))
	if len(state.list) > 0 {
		list := state.list
		c.monitors.Store(&list)
	}
}

// Stop unhooks and ends the message loop and worker.
func (c *Controller) Stop() {
	c.stopOnce.Do(func() {
		activeController.CompareAndSwap(c, nil)
		close(c.stop)
		if c.hook != 0 {
			procUnhookWindowsHookEx.Call(c.hook)
		}
		if c.thread != 0 {
			procPostThreadMessageW.Call(uintptr(c.thread), wmQuit, 0, 0)
		}
	})
}

func (c *Controller) loop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	c.thread = uint32(getCurrentThreadID())
	hmod := uintptr(0)
	hook, _, err := procSetWindowsHookExW.Call(whMouseLL,
		sharedHookCB, hmod, 0)
	if hook == 0 {
		c.ready <- fmt.Errorf("SetWindowsHookExW: %w", err)
		return
	}
	c.hook = hook
	c.ready <- nil

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (c *Controller) hookProc(nCode int32, wParam uintptr, lParam unsafe.Pointer) uintptr {
	if nCode < 0 {
		return callNext(nCode, wParam, uintptr(lParam))
	}
	if wParam != wmMouseWheel {
		return callNext(nCode, wParam, uintptr(lParam))
	}
	ms := (*msllhookstruct)(lParam)
	delta := int16(ms.MouseData >> 16)
	hit := delta != 0 && c.hit(ms.Pt) && !isFullscreenApp()
	if hookDebug {
		log.Printf("hook wheel at %d,%d delta=%d hit=%v", ms.Pt.X, ms.Pt.Y, delta, hit)
	}
	if !hit {
		return callNext(nCode, wParam, uintptr(lParam))
	}
	select {
	case c.ch <- delta:
	default:
		// The worker is behind; let this notch through rather than block
		// the system's hook thread.
		return callNext(nCode, wParam, uintptr(lParam))
	}
	return 1
}

func (c *Controller) hit(p point) bool {
	if ptr := c.monitors.Load(); ptr != nil && len(*ptr) > 0 {
		for _, m := range *ptr {
			if p.X >= m.rc.Left && p.X < m.rc.Right && p.Y >= m.rc.Top && p.Y < m.rc.Bottom {
				return edgeHit(p, m.rc, m.thickness, c.opts.Edges)
			}
		}
		// Pointer outside cached bounds (display topology changed): fall through to live query.
	}
	hmon, _, _ := procMonitorFromPoint.Call(
		uintptr(uint32(p.X))|uintptr(uint32(p.Y))<<32, monitorNearest)
	if hmon == 0 {
		return false
	}
	mi := monitorInfo{CbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return false
	}
	dpi := uint32(96)
	var dx, dy uint32
	if r, _, _ := procGetDpiForMonitor.Call(hmon, dpiEffective,
		uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); r == 0 && dx > 0 {
		dpi = dx
	}
	return edgeHit(p, mi.RcMonitor, edgeThickness(c.opts.ThicknessDIP, dpi), c.opts.Edges)
}

// edgeThickness converts the hot zone's DIPs to the monitor's pixels; the
// zone is never thinner than the pixel row the pointer stops on.
func edgeThickness(dip int, dpi uint32) int32 {
	return max(int32(math.Round(float64(dip)*float64(dpi)/96)), 1)
}

// edgeHit reports whether p lies within thickness pixels of a selected edge
// of the monitor r, whose Right and Bottom are exclusive: a thickness of n
// covers exactly n rows or columns on every edge.
func edgeHit(p point, r rect, thickness int32, edges Edges) bool {
	return edges&EdgeBottom != 0 && p.Y >= r.Bottom-thickness ||
		edges&EdgeTop != 0 && p.Y < r.Top+thickness ||
		edges&EdgeLeft != 0 && p.X < r.Left+thickness ||
		edges&EdgeRight != 0 && p.X >= r.Right-thickness
}

func (c *Controller) worker() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	session := newAudioSession()
	defer session.close()

	refreshTicker := time.NewTicker(10 * time.Second)
	defer refreshTicker.Stop()

	for {
		select {
		case <-c.stop:
			return
		case <-refreshTicker.C:
			c.refreshMonitors()
		case delta := <-c.ch:
			total := int32(delta)
		drain:
			for {
				select {
				case next := <-c.ch:
					total += int32(next)
				default:
					break drain
				}
			}
			if total == 0 {
				continue
			}
			steps := float32(total) / 120
			state, err := session.adjust(steps, c.opts.StepPercent)
			if err != nil {
				log.Printf("volume: %v", err)
				continue
			}
			if c.opts.OnChange != nil {
				c.opts.OnChange(state)
			}
		}
	}
}

func callNext(nCode int32, wParam, lParam uintptr) uintptr {
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

func getCurrentThreadID() uint32 {
	r, _, _ := procGetCurrentThreadId.Call()
	return uint32(r)
}

func isFullscreenApp() bool {
	var state uint32
	hr, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state)))
	if hr != 0 {
		return false
	}
	return state == qunsBusy || state == qunsRunningD3DFullscreen || state == qunsPresentationMode
}
