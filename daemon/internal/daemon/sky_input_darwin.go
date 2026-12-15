package daemon

// Quartz pointer operations adapted from OpenSky. The system grants posting
// access. The click location uses global display points, including Retina.
import (
	"context"
	"math"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

type skyCGPoint struct{ X, Y float64 }
type skyCGRect struct{ X, Y, Width, Height float64 }
type skyQuartz struct {
	preflight   func() bool
	request     func() bool
	bounds      func(uint32) skyCGRect
	flags       func(int32) uint64
	held        func(int32, uint32) bool
	create      func(uintptr) uintptr
	position    func(uintptr) skyCGPoint
	mouse       func(uintptr, uint32, skyCGPoint, uint32) uintptr
	wheel       func(uintptr, uint32, uint32, int32, int32, int32) uintptr
	setLocation func(uintptr, skyCGPoint)
	field       func(uintptr, uint32, int64)
	postEvent   func(uint32, uintptr)
	release     func(uintptr)
}

var skyQuartzAPI = sync.OnceValue(func() *skyQuartz {
	lib, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	q := new(skyQuartz)
	for symbol, fn := range map[string]any{
		"CGPreflightPostEventAccess": &q.preflight, "CGRequestPostEventAccess": &q.request,
		"CGDisplayBounds": &q.bounds, "CGEventSourceFlagsState": &q.flags, "CGEventSourceButtonState": &q.held,
		"CGEventCreate": &q.create, "CGEventGetLocation": &q.position,
		"CGEventCreateMouseEvent": &q.mouse, "CGEventCreateScrollWheelEvent2": &q.wheel,
		"CGEventSetLocation": &q.setLocation, "CGEventSetIntegerValueField": &q.field,
		"CGEventPost": &q.postEvent, "CFRelease": &q.release,
	} {
		addr, err := purego.Dlsym(lib, symbol)
		if err != nil {
			return nil
		}
		purego.RegisterFunc(fn, addr)
	}
	return q
})

type skyMac struct {
	*skyQuartz
	d skyDisplay
}

func openSkyInput(d skyDisplay) skyInput {
	q := skyQuartzAPI()
	if q == nil || (!q.preflight() && !q.request()) {
		return nil
	}
	return &skyGuard{d: d, platform: skyMac{q, d}}
}
func (m skyMac) sample(x, y int) (skyFocus, bool) {
	if !m.preflight() || m.flags(0)&0x1e0000 != 0 || m.held(0, 0) || m.held(0, 1) || m.held(0, 2) {
		return skyFocus{}, false
	}
	b := m.bounds(m.d.ID)
	if b != (skyCGRect{float64(m.d.X), float64(m.d.Y), float64(m.d.Width), float64(m.d.Height)}) {
		return skyFocus{}, false
	}
	// A process serial number only. No window titles or application contents.
	ctx, cancel := context.WithTimeout(context.Background(), 650*time.Millisecond)
	defer cancel()
	front, err := exec.CommandContext(ctx, "/usr/bin/lsappinfo", "front").Output()
	if err != nil {
		return skyFocus{}, false
	}
	e := m.create(0)
	if e == 0 {
		return skyFocus{}, false
	}
	defer m.release(e)
	pos := m.position(e)
	return skyFocus{int(math.Round(pos.X)), int(math.Round(pos.Y)), strings.TrimSpace(string(front)), uintptr(m.d.ID)}, true
}

func (m skyMac) post(ctx context.Context, op string, x, y int, f skyFocus) bool {
	point := skyCGPoint{float64(x), float64(y)}
	var events []uintptr
	switch op {
	case "click":
		events = []uintptr{m.mouse(0, 1, point, 0), m.mouse(0, 2, point, 0)}
	case "scroll_up", "scroll_down":
		lines := int32(3)
		if op == "scroll_down" {
			lines = -lines
		}
		events = []uintptr{m.wheel(0, 1, 1, lines, 0, 0)}
	default:
		return false
	}
	valid := true
	for _, e := range events {
		if e == 0 {
			valid = false
		} else {
			defer m.release(e)
		}
	}
	if !valid || ctx.Err() != nil || !m.preflight() {
		return false
	}
	for _, e := range events {
		if op == "click" {
			m.field(e, 1, 1)
		} else {
			m.setLocation(e, point)
		}
		m.postEvent(0, e)
	}
	return true
}
