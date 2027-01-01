package daemon

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// Bind to the client of the focused X11 window. A decoration or an
// unrelated top-level must never receive the shortcut or search phrase.
func (p *skyX11) focusPID() uint32 {
	if !p.focused(p.window) {
		return 0
	}
	const name = "_NET_WM_PID"
	a, e := xproto.InternAtom(p.c, true, uint16(len(name)), name).Reply()
	if e != nil || a == nil || a.Atom == 0 {
		return 0
	}
	for w, depth := p.focus, 0; w != 0 && w != p.root && depth < 32; depth++ {
		v, e := xproto.GetProperty(p.c, false, w, a.Atom, xproto.AtomCardinal, 0, 1).Reply()
		if e != nil || v == nil {
			return 0
		}
		if v.Format == 32 && len(v.Value) == 4 && v.BytesAfter == 0 {
			return xgb.Get32(v.Value)
		}
		if w == p.window {
			break
		}
		tree, e := xproto.QueryTree(p.c, w).Reply()
		if e != nil || tree == nil {
			return 0
		}
		w = tree.Parent
	}
	return 0
}

func (p *skyX11) browserPID() uint32 {
	pid := p.focusPID()
	if pid == 0 {
		return 0
	}
	exe, e := os.Readlink("/proc/" + strconv.FormatUint(uint64(pid), 10) + "/exe")
	if e == nil {
		switch filepath.Base(exe) {
		case "chrome", "chromium", "firefox", "firefox-bin", "brave", "msedge":
			return pid
		}
	}
	return 0
}

// Resolve the fixed shortcut on the current keyboard. Reject alternate
// symbols, remapped modifiers and held keys rather than guessing keycodes.
func (p *skyX11) findBinding() (byte, byte, bool) {
	setup := xproto.Setup(p.c)
	keys, e := xproto.GetKeyboardMapping(p.c, setup.MinKeycode, byte(setup.MaxKeycode-setup.MinKeycode+1)).Reply()
	if e != nil || keys == nil || keys.KeysymsPerKeycode == 0 {
		return 0, 0, false
	}
	mods, e := xproto.GetModifierMapping(p.c).Reply()
	if e != nil || mods == nil || mods.KeycodesPerModifier == 0 {
		return 0, 0, false
	}
	width := int(mods.KeycodesPerModifier)
	control := mods.Keycodes[2*width : 3*width]
	var ctrl, f byte
	for i := 0; i < len(keys.Keysyms); i += int(keys.KeysymsPerKeycode) {
		k := setup.MinKeycode + xproto.Keycode(i/int(keys.KeysymsPerKeycode))
		switch keys.Keysyms[i] {
		case 0xffe3:
			if slices.Contains(control, k) {
				ctrl = byte(k)
			}
		case 'f':
			if !slices.Contains(mods.Keycodes, k) {
				f = byte(k)
			}
		}
	}
	held, e := xproto.QueryKeymap(p.c).Reply()
	if e != nil || held == nil {
		return 0, 0, false
	}
	for _, mask := range held.Keys {
		if mask != 0 {
			return 0, 0, false
		}
	}
	return ctrl, f, ctrl != 0 && f != 0
}

func (p *skyX11) find(ctx context.Context, r skyRequest) (ok bool) {
	ctrl, f, valid := p.findBinding()
	if !valid || p.browser == 0 || p.browserPID() != p.browser {
		return false
	}
	if _, _, w := p.location(r); w != p.window || ctx.Err() != nil {
		return false
	}
	if xtest.FakeInputChecked(p.c, xproto.KeyPress, ctrl, 0, 0, 0, 0, 0).Check() != nil {
		return false
	}
	defer func() {
		err := xtest.FakeInputChecked(p.c, xproto.KeyRelease, ctrl, 0, 0, 0, 0, 0).Check()
		ok = ok && err == nil && ctx.Err() == nil
	}()
	cursor, front, down := p.cursorWith(xproto.ModMaskControl)
	if !down || front != p.focus || cursor.RootX != p.x || cursor.RootY != p.y || ctx.Err() != nil {
		return false
	}
	press := xtest.FakeInputChecked(p.c, xproto.KeyPress, f, 0, 0, 0, 0, 0)
	release := xtest.FakeInputChecked(p.c, xproto.KeyRelease, f, 0, 0, 0, 0, 0)
	return press.Check() == nil && release.Check() == nil
}
