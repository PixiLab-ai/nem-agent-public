package daemon

// Single, locally confirmed pointer gestures on an X11 display. No keyboard
// injection, arbitrary button numbers or shell commands.
import (
	"context"
	"os"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xinerama"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

type skyX11 struct {
	c             *xgb.Conn
	root          xproto.Window
	display       skyDisplay
	focus, window xproto.Window
	x, y          int16
	xinerama      bool
}

func openSkyInput(d skyDisplay) skyInput {
	if os.Getenv("XDG_SESSION_TYPE") != "x11" || os.Getenv("DISPLAY") == "" || d.Width < 1 || d.Height < 1 ||
		d.X < 0 || d.Y < 0 || d.X > 32767 || d.Y > 32767 || d.Width > 32768-d.X || d.Height > 32768-d.Y {
		return nil
	}
	c, err := xgb.NewConn()
	if err != nil {
		return nil
	}
	p := &skyX11{c: c, root: xproto.Setup(c).DefaultScreen(c).Root, display: d, xinerama: xinerama.Init(c) == nil}
	if xtest.Init(c) != nil || !p.matches() {
		p.close()
		return nil
	}
	return p
}

func (p *skyX11) close() { p.c.Close() }

func (p *skyX11) matches() bool {
	if p.xinerama {
		list, err := xinerama.QueryScreens(p.c).Reply()
		if err != nil || list == nil {
			return false
		}
		for _, s := range list.ScreenInfo {
			if p.display == (skyDisplay{int(s.XOrg), int(s.YOrg), int(s.Width), int(s.Height), 0}) {
				return true
			}
		}
		if len(list.ScreenInfo) > 0 {
			return false
		}
	}
	g, err := xproto.GetGeometry(p.c, xproto.Drawable(p.root)).Reply()
	return err == nil && g != nil && p.display == (skyDisplay{0, 0, int(g.Width), int(g.Height), 0})
}

func (p *skyX11) current() (*xproto.QueryPointerReply, xproto.Window, bool) {
	cursor, e := xproto.QueryPointer(p.c, p.root).Reply()
	if e != nil || cursor == nil || !cursor.SameScreen || cursor.Mask&^(xproto.ModMaskLock|xproto.ModMask2) != 0 {
		return nil, 0, false
	}
	f, e := xproto.GetInputFocus(p.c).Reply()
	if e != nil || f == nil {
		return nil, 0, false
	}
	return cursor, f.Focus, true
}

func (p *skyX11) arm() bool {
	pos, f, ok := p.current()
	if !ok || !p.matches() {
		return false
	}
	p.x, p.y, p.focus, p.window = pos.RootX, pos.RootY, f, 0
	return true
}

func (p *skyX11) location(r skyRequest) (int16, int16, xproto.Window) {
	pos, f, ok := p.current()
	if !ok || f != p.focus || (p.window != 0 && (pos.RootX != p.x || pos.RootY != p.y)) || !p.matches() ||
		!(r.X >= 0 && r.X <= 1 && r.Y >= 0 && r.Y <= 1) {
		return 0, 0, 0
	}
	// During capture and vision only focus matters. Bind the cursor
	// at preview, then require the exact position when sending input.
	if p.window == 0 {
		p.x, p.y = pos.RootX, pos.RootY
	}
	dx, dy, valid := p.display.point(r)
	if !valid {
		return 0, 0, 0
	}
	x, y := int16(dx), int16(dy)
	a, err := xproto.TranslateCoordinates(p.c, p.root, p.root, x, y).Reply()
	if err != nil || a == nil || !a.SameScreen {
		return 0, 0, 0
	}
	return x, y, a.Child
}

func (p *skyX11) preview(r skyRequest) bool {
	_, _, p.window = p.location(r)
	return p.window != 0
}

func (p *skyX11) apply(ctx context.Context, r skyRequest) bool {
	var button byte
	switch r.Type {
	case "click":
		button = 1
	case "scroll_up":
		button = 4
	case "scroll_down":
		button = 5
	default:
		return false
	}
	x, y, w := p.location(r)
	if ctx.Err() != nil || w == 0 || p.window != w {
		return false
	}
	p.window = 0
	if xtest.FakeInputChecked(p.c, xproto.MotionNotify, 0, 0, p.root, x, y, 0).Check() != nil {
		return false
	}
	cursor, focus, ok := p.current()
	if !ok || focus != p.focus || cursor.Child != w || cursor.RootX != x || cursor.RootY != y || ctx.Err() != nil {
		return false
	}
	// Always release even if cancellation arrives after the press.
	down := xtest.FakeInputChecked(p.c, xproto.ButtonPress, button, 0, 0, 0, 0, 0)
	up := xtest.FakeInputChecked(p.c, xproto.ButtonRelease, button, 0, 0, 0, 0, 0)
	return down.Check() == nil && up.Check() == nil
}
