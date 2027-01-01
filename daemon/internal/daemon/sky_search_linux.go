package daemon

import (
	"context"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
)

// Only inspect the active process, only the branch under the verified
// point, and never fetch values from unrelated fields.
type skyField struct {
	Bus  string
	Path dbus.ObjectPath
}
type skyRect struct{ X, Y, W, H int32 }

const atspi = "org.a11y.atspi."

func skyUnixBus(address string) bool {
	return (strings.HasPrefix(address, "unix:path=") || strings.HasPrefix(address, "unix:abstract=")) && !strings.Contains(address, ";")
}
func skyLocalBus() string {
	a := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if skyUnixBus(a) {
		return a
	}
	return ""
}

func skyAccessibility(ctx context.Context) (*dbus.Conn, error) {
	session, err := dbus.Connect(skyLocalBus(), dbus.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer session.Close()
	var addr string
	err = session.Object("org.a11y.Bus", "/org/a11y/bus").CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&addr)
	if err != nil || !skyUnixBus(addr) {
		return nil, err
	}
	return dbus.Connect(addr, dbus.WithContext(ctx))
}

func (n skyField) object(bus *dbus.Conn) dbus.BusObject { return bus.Object(n.Bus, n.Path) }
func (n skyField) children(ctx context.Context, bus *dbus.Conn) []skyField {
	var out []skyField
	if n.object(bus).CallWithContext(ctx, atspi+"Accessible.GetChildren", 0).Store(&out) != nil {
		return nil
	}
	return out
}

func (n skyField) empty(ctx context.Context, bus *dbus.Conn) bool {
	obj := n.object(bus)
	var state []uint32
	if obj.CallWithContext(ctx, atspi+"Accessible.GetState", 0).Store(&state) != nil || len(state) < 2 {
		return false
	}
	// ATSPI_STATE_EDITABLE, FOCUSED, SENSITIVE, SHOWING and VISIBLE.
	// Reject multi-line, protected or read-only widgets.
	const required = 1<<7 | 1<<12 | 1<<24 | 1<<25 | 1<<30
	if state[0]&required != required || state[0]&(1<<17) != 0 || state[1]&(1<<(43-32)) != 0 {
		return false
	}
	var role uint32
	if obj.CallWithContext(ctx, atspi+"Accessible.GetRole", 0).Store(&role) != nil || role != 79 && role != 61 {
		return false
	} // ENTRY or TEXT only
	var name string
	if obj.CallWithContext(ctx, atspi+"Accessible.GetRoleName", 0).Store(&name) != nil {
		return false
	}
	var attrs map[string]string
	if obj.CallWithContext(ctx, atspi+"Accessible.GetAttributes", 0).Store(&attrs) != nil {
		return false
	}
	// A label saying "Search" on a generic text field is insufficient.
	if name != "search box" && attrs["xml-roles"] != "searchbox" && attrs["text-input-type"] != "search" {
		return false
	}
	var length dbus.Variant
	return obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, atspi+"Text", "CharacterCount").Store(&length) == nil && length.Value() == int32(0)
}

func searchFieldAt(ctx context.Context, bus *dbus.Conn, pid uint32, x, y int32) (skyField, bool) {
	registry := skyField{atspi + "Registry", "/org/a11y/atspi/accessible/root"}
	var found skyField
	count := 0
	remaining := 128
	var visit func(skyField, int)
	visit = func(node skyField, depth int) {
		remaining--
		if remaining < 0 || depth > 24 || ctx.Err() != nil || count > 1 || !node.Path.IsValid() {
			return
		}
		var rect skyRect
		if node.object(bus).CallWithContext(ctx, atspi+"Component.GetExtents", 0, uint32(0)).Store(&rect) != nil ||
			x < rect.X || x >= rect.X+rect.W || y < rect.Y || y >= rect.Y+rect.H {
			return
		}
		if node.empty(ctx, bus) {
			found = node
			count++
			return
		}
		for _, child := range node.children(ctx, bus) {
			if child.Bus == node.Bus && child != node {
				visit(child, depth+1)
			}
		}
	}
	for _, app := range registry.children(ctx, bus) {
		if ctx.Err() != nil || !strings.HasPrefix(app.Bus, ":") || !app.Path.IsValid() {
			continue
		}
		var owner uint32
		if bus.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetConnectionUnixProcessID", 0, app.Bus).Store(&owner) != nil || owner != pid {
			continue
		}
		for _, win := range app.children(ctx, bus) {
			if win.Bus == app.Bus {
				visit(win, 0)
			}
		}
	}
	return found, count == 1 && remaining >= 0 && ctx.Err() == nil
}

func (p *skyX11) search(parent context.Context, r skyRequest, apply bool) bool {
	ctx, cancel := context.WithTimeout(parent, 1200*time.Millisecond)
	defer cancel()
	pid := p.focusPID()
	if pid == 0 || skyLocalBus() == "" || r.Text == "" || ctx.Err() != nil {
		return false
	}
	x, y, w := p.location(r)
	if w == 0 || w != p.window {
		return false
	}
	bus, err := skyAccessibility(ctx)
	if err != nil || bus == nil {
		return false
	}
	defer bus.Close()
	field, ok := searchFieldAt(ctx, bus, pid, int32(x), int32(y))
	if !ok {
		return false
	}
	if !apply {
		p.field = field
		return true
	}
	if field != p.field || p.focusPID() != pid || !field.empty(ctx, bus) {
		return false
	}
	if _, _, now := p.location(r); now != w || ctx.Err() != nil {
		return false
	}
	obj := field.object(bus)
	var inserted bool
	n := int32(utf8.RuneCountInString(r.Text))
	if obj.CallWithContext(ctx, atspi+"EditableText.InsertText", 0, int32(0), r.Text, n).Store(&inserted) != nil || !inserted {
		return false
	}
	var actual string
	return obj.CallWithContext(ctx, atspi+"Text.GetText", 0, int32(0), n).Store(&actual) == nil && actual == r.Text && ctx.Err() == nil
}
