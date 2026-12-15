package daemon

// Adapted from OpenSky's user32 pointer handling. Send one checked batch so
// the OS reports how many events it accepted. Only a left click or one detent.
import (
	"context"
	"runtime"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	skyUser32      = windows.NewLazySystemDLL("user32.dll")
	skyDPI         = skyUser32.NewProc("SetThreadDpiAwarenessContext")
	skyCursor      = skyUser32.NewProc("GetCursorPos")
	skyMove        = skyUser32.NewProc("SetCursorPos")
	skyForeground  = skyUser32.NewProc("GetForegroundWindow")
	skyWindow      = skyUser32.NewProc("WindowFromPoint")
	skyMonitor     = skyUser32.NewProc("MonitorFromPoint")
	skyMonitorInfo = skyUser32.NewProc("GetMonitorInfoW")
	skyKey         = skyUser32.NewProc("GetAsyncKeyState")
	skySend        = skyUser32.NewProc("SendInput")
)

type skyWin struct{ d skyDisplay }

func openSkyInput(d skyDisplay) skyInput {
	if unsafe.Sizeof(uintptr(0)) != 8 || d.Width <= 0 || d.Height <= 0 || skyDPI.Find() != nil {
		return nil
	}
	return &skyGuard{d: d, platform: skyWin{d}}
}

func skyWithPixels() func() {
	runtime.LockOSThread()
	old, _, _ := skyDPI.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
	if old == 0 {
		runtime.UnlockOSThread()
		return nil
	}
	return func() { skyDPI.Call(old); runtime.UnlockOSThread() }
}

func (w skyWin) sample(x, y int) (skyFocus, bool) {
	restore := skyWithPixels()
	if restore == nil {
		return skyFocus{}, false
	}
	defer restore()
	return w.pixels(x, y)
}

func (w skyWin) pixels(x, y int) (skyFocus, bool) {
	point := uintptr(uint32(x)) | uintptr(uint32(y))<<32
	monitor, _, _ := skyMonitor.Call(point, 0)
	var info struct {
		size          uint32
		monitor, work [4]int32
		flags         uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, _ := skyMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	b := info.monitor
	if ok == 0 || w.d != (skyDisplay{int(b[0]), int(b[1]), int(b[2] - b[0]), int(b[3] - b[1]), 0}) {
		return skyFocus{}, false
	}
	for _, key := range []uintptr{1, 2, 4, 5, 6, 16, 17, 18, 91, 92} {
		down, _, _ := skyKey.Call(key)
		if down&0x8000 != 0 {
			return skyFocus{}, false
		}
	}
	var p [2]int32
	ok, _, _ = skyCursor.Call(uintptr(unsafe.Pointer(&p)))
	front, _, _ := skyForeground.Call()
	target, _, _ := skyWindow.Call(point)
	return skyFocus{int(p[0]), int(p[1]), strconv.FormatUint(uint64(front), 10), target}, ok != 0 && front != 0
}

func (w skyWin) post(ctx context.Context, op string, x, y int, f skyFocus) bool {
	// Win64 INPUT with an aligned MOUSEINPUT union.
	type input struct {
		kind, pad         uint32
		dx, dy            int32
		data, flags, time uint32
		extra             uintptr
	}
	var batch [2]input
	n := uintptr(1)
	switch op {
	case "click":
		batch[0].flags = 2
		batch[1].flags = 4
		n = 2
	case "scroll_down":
		batch[0].flags = 0x800
		batch[0].data = ^uint32(119)
	case "scroll_up":
		batch[0].flags = 0x800
		batch[0].data = 120
	default:
		return false
	}
	restore := skyWithPixels()
	if restore == nil {
		return false
	}
	defer restore()
	if ctx.Err() != nil {
		return false
	}
	moved, _, _ := skyMove.Call(uintptr(x), uintptr(y))
	if moved == 0 {
		return false
	}
	f.x, f.y = x, y
	if now, ok := w.pixels(x, y); !ok || now != f || ctx.Err() != nil {
		return false
	}
	sent, _, _ := skySend.Call(n, uintptr(unsafe.Pointer(&batch[0])), unsafe.Sizeof(batch[0]))
	if n == 2 && sent == 1 {
		skySend.Call(1, uintptr(unsafe.Pointer(&batch[1])), unsafe.Sizeof(batch[1]))
	}
	return sent == n
}
