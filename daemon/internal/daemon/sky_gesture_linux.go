package daemon

import (
	"context"
	"time"

	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// The shell may offer less. Only this X11 driver implements extra gestures.
func (p *skyX11) gestures(want skyGestures) skyGestures {
	return skyGestures{Right: want.Right, Drag: want.Drag, Find: want.Find, Search: want.Search && skyLocalBus() != ""}
}

// X11 focus can be a child several levels inside the managed top-level.
// Never extend a task into a second window or a focus-follows-pointer root.
func (p *skyX11) focused(w xproto.Window) bool {
	if w == 0 || p.skyForeground() == "" {
		return false
	}
	for f, depth := p.focus, 0; depth < 32 && f != 0 && f != p.root; depth++ {
		if f == w {
			return true
		}
		tree, err := xproto.QueryTree(p.c, f).Reply()
		if err != nil || tree == nil {
			return false
		}
		f = tree.Parent
	}
	return false
}

const dragSteps = 12

func dragPixel(a, b int16, i int) int16 {
	return int16(int(a) + (int(b)-int(a))*i/dragSteps)
}

func (p *skyX11) path(r skyRequest, w xproto.Window, x, y int16) (int16, int16, bool) {
	if !r.End.valid(r.X, r.Y) {
		return 0, 0, false
	}
	ex, ey, to := p.location(skyRequest{X: *r.End.X, Y: *r.End.Y})
	if to != w || ex == x && ey == y {
		return 0, 0, false
	}
	for i := 1; i < dragSteps; i++ {
		spot, err := xproto.TranslateCoordinates(p.c, p.root, p.root, dragPixel(x, ex, i), dragPixel(y, ey, i)).Reply()
		if err != nil || spot == nil || !spot.SameScreen || spot.Child != w {
			return 0, 0, false
		}
	}
	return ex, ey, true
}

// Every exit, including a disconnect or a human taking over between
// samples, releases button 1. Never warp back to finish a canceled move.
func (p *skyX11) drag(ctx context.Context, w xproto.Window, x, y, ex, ey int16) (ok bool) {
	if ctx.Err() != nil || xtest.FakeInputChecked(p.c, xproto.ButtonPress, 1, 0, 0, 0, 0, 0).Check() != nil {
		return false
	}
	defer func() {
		err := xtest.FakeInputChecked(p.c, xproto.ButtonRelease, 1, 0, 0, 0, 0, 0).Check()
		ok = ok && err == nil && ctx.Err() == nil
	}()
	step := time.NewTicker(12 * time.Millisecond)
	defer step.Stop()
	for i := 0; i <= dragSteps; i++ {
		select {
		case <-ctx.Done():
			return false
		case <-step.C:
		}
		cursor, f, held := p.cursorWith(xproto.ButtonMask1)
		if !held || f != p.focus || cursor.Child != w || cursor.RootX != dragPixel(x, ex, i) || cursor.RootY != dragPixel(y, ey, i) || !p.matches() || ctx.Err() != nil {
			return false
		}
		if i == dragSteps {
			return true
		}
		if xtest.FakeInputChecked(p.c, xproto.MotionNotify, 0, 0, p.root, dragPixel(x, ex, i+1), dragPixel(y, ey, i+1), 0).Check() != nil {
			return false
		}
	}
	return false
}
