package daemon

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// Opt-in only. Create the display here and use its assigned number. Never
// generate input on the display where the test was launched.
func TestSkyDisposableX11(t *testing.T) {
	bin := os.Getenv("NEMSKY_TEST_XVFB")
	if bin == "" {
		t.Skip("set NEMSKY_TEST_XVFB to an Xvfb executable for the disposable X11 test")
	}
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	defer wr.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	home := t.TempDir()
	auth := filepath.Join(home, "auth")
	if err := os.WriteFile(auth, nil, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, "-displayfd", "3", "-screen", "0", "1024x768x24", "-nolisten", "tcp", "-noreset")
	cmd.ExtraFiles = []*os.File{wr}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()
	wr.Close()
	line, err := bufio.NewReader(rd).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	id, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || id < 0 {
		t.Fatal("missing Xvfb display")
	}
	t.Setenv("DISPLAY", ":"+strconv.Itoa(id))
	t.Setenv("XAUTHORITY", auth)
	t.Setenv("XDG_SESSION_TYPE", "x11")
	c, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	root := xproto.Setup(c).DefaultScreen(c)
	win, err := xproto.NewWindowId(c)
	if err != nil {
		t.Fatal(err)
	}
	mask := uint32(xproto.EventMaskButtonPress | xproto.EventMaskButtonRelease)
	if err := xproto.CreateWindowChecked(c, root.RootDepth, win, root.Root, 100, 100, 640, 480, 0, xproto.WindowClassInputOutput, root.RootVisual, xproto.CwEventMask, []uint32{mask}).Check(); err != nil {
		t.Fatal(err)
	}
	if err := xproto.MapWindowChecked(c, win).Check(); err != nil {
		t.Fatal(err)
	}
	driver := openSkyInput(skyDisplay{Width: 1024, Height: 768})
	if driver == nil {
		t.Fatal("no X11 input")
	}
	defer driver.close()
	if err := xproto.SetInputFocusChecked(c, xproto.InputFocusNone, win, xproto.TimeCurrentTime).Check(); err != nil {
		t.Fatal(err)
	}
	for i, op := range []string{"click", "scroll_up", "scroll_down", "right_click"} {
		r := skyRequest{Type: op, X: .25, Y: .5}
		if !driver.arm() || !driver.preview(r) || !driver.apply(ctx, r) {
			t.Fatalf("gesture failed %s", op)
		}
		if driver.apply(ctx, r) {
			t.Fatal("input replayed")
		}
		ev, e := c.WaitForEvent()
		press, ok := ev.(xproto.ButtonPressEvent)
		if e != nil || !ok || press.RootX != 256 || press.RootY != 384 || press.Detail != []xproto.Button{1, 4, 5, 3}[i] {
			t.Fatalf("wrong press: %v %v", ev, e)
		}
		ev, e = c.WaitForEvent()
		release, ok := ev.(xproto.ButtonReleaseEvent)
		if e != nil || !ok || release.Detail != press.Detail {
			t.Fatalf("wrong release: %v", ev)
		}
	}
	if err := xtest.Init(c); err != nil {
		t.Fatal(err)
	}
	endX, endY := .625, .25
	drag := skyRequest{Type: "drag", X: .25, Y: .5, End: &skyEnd{X: &endX, Y: &endY}}
	if !driver.arm() || !driver.preview(drag) || !driver.apply(ctx, drag) {
		t.Fatal("drag failed")
	}
	ev, _ := c.WaitForEvent()
	press, ok := ev.(xproto.ButtonPressEvent)
	if !ok || press.Detail != 1 || press.RootX != 256 || press.RootY != 384 {
		t.Fatal("wrong drag start", ev)
	}
	ev, _ = c.WaitForEvent()
	release, ok := ev.(xproto.ButtonReleaseEvent)
	if !ok || release.Detail != 1 || release.RootX != 640 || release.RootY != 192 {
		t.Fatal("wrong drag end", ev)
	}
	for _, interrupt := range []string{"cancel", "takeover", "focus"} {
		if !driver.arm() || !driver.preview(drag) {
			t.Fatal("no preview", interrupt)
		}
		move, stop := context.WithCancel(ctx)
		done := make(chan bool, 1)
		go func() { done <- driver.apply(move, drag) }()
		ev, _ = c.WaitForEvent()
		if _, ok := ev.(xproto.ButtonPressEvent); !ok {
			stop()
			t.Fatal("no press", ev)
		}
		switch interrupt {
		case "cancel":
			stop()
		case "takeover":
			if e := xproto.WarpPointerChecked(c, 0, root.Root, 0, 0, 0, 0, 115, 142).Check(); e != nil {
				stop()
				t.Fatal(e)
			}
		case "focus":
			if e := xproto.SetInputFocusChecked(c, xproto.InputFocusNone, root.Root, xproto.TimeCurrentTime).Check(); e != nil {
				stop()
				t.Fatal(e)
			}
		}
		accepted := <-done
		stop()
		if accepted {
			t.Fatal("ignored", interrupt)
		}
		ev, _ = c.WaitForEvent()
		release, ok = ev.(xproto.ButtonReleaseEvent)
		if !ok || release.Detail != 1 || release.RootX == 640 || interrupt == "takeover" && release.RootX != 115 {
			t.Fatal("failed to release", interrupt, ev)
		}
		pos, err := xproto.QueryPointer(c, root.Root).Reply()
		if err != nil || pos.Mask&xproto.ButtonMask1 != 0 {
			t.Fatal("stuck button")
		}
	}
	if driver.arm() && driver.preview(drag) {
		t.Fatal("drag when root focused")
	}
	if err := xproto.SetInputFocusChecked(c, xproto.InputFocusNone, win, xproto.TimeCurrentTime).Check(); err != nil {
		t.Fatal(err)
	}
	endX = .95
	if !driver.arm() || driver.preview(drag) {
		t.Fatal("cross-window drag")
	}
	// Xvfb's default Shift_L key. This press exists on the disposable screen only.
	if e := xtest.FakeInputChecked(c, xproto.KeyPress, 50, 0, 0, 0, 0, 0).Check(); e != nil {
		t.Fatal(e)
	}
	if driver.arm() {
		t.Fatal("ignored held modifier")
	}
	if e := xtest.FakeInputChecked(c, xproto.KeyRelease, 50, 0, 0, 0, 0, 0).Check(); e != nil {
		t.Fatal(e)
	}
	r := skyRequest{Type: "click", X: .4, Y: .3}
	if !driver.arm() || !driver.preview(r) {
		t.Fatal("missing preview")
	}
	if e := xproto.WarpPointerChecked(c, 0, root.Root, 0, 0, 0, 0, 10, 10).Check(); e != nil {
		t.Fatal(e)
	}
	if driver.apply(ctx, r) {
		t.Fatal("ignored human takeover")
	}
	if !driver.arm() || !driver.preview(r) {
		t.Fatal("second preview failed")
	}
	if err := xproto.UnmapWindowChecked(c, win).Check(); err != nil {
		t.Fatal(err)
	}
	if driver.apply(ctx, r) {
		t.Fatal("ignored vanished target")
	}
	for {
		ev, e := c.PollForEvent()
		if e != nil {
			t.Fatal(e)
		}
		if ev == nil {
			break
		}
		// The first XTest key on a fresh display announces its keymap.
		if _, ok := ev.(xproto.MappingNotifyEvent); !ok {
			t.Fatal("extra input", ev)
		}
	}
	if bin := os.Getenv("NEMSKY_TEST_GTK"); bin != "" {
		if cmd := exec.CommandContext(ctx, "setxkbmap", "-layout", "fr"); cmd.Run() != nil {
			t.Fatal("test keyboard layout unavailable")
		}
		if _, _, ok := driver.(*skyX11).findBinding(); !ok {
			t.Fatal("no Ctrl+F on French keymap")
		}
		testSkySearchWidget(t, ctx, c, driver.(*skyX11), bin)
	}
}

// Invoked only inside the Xvfb created above. The GTK bus is private to
// this test and even its home and runtime directories are disposable.
func testSkySearchWidget(t *testing.T, ctx context.Context, c *xgb.Conn, p *skyX11, python string) {
	t.Helper()
	home := t.TempDir()
	if e := os.Chmod(home, 0700); e != nil {
		t.Fatal(e)
	}
	for _, k := range []string{"HOME", "XDG_RUNTIME_DIR"} {
		t.Setenv(k, home)
	}
	for _, k := range []string{"WAYLAND_DISPLAY", "DBUS_SESSION_BUS_ADDRESS", "AT_SPI_BUS_ADDRESS"} {
		t.Setenv(k, "")
	}
	cmd := exec.CommandContext(ctx, "dbus-run-session", "--", python, "-u", "-c", `
import dbus,gi,os,sys
os.environ.pop("AT_SPI_BUS_ADDRESS",None)
os.environ.update(GDK_BACKEND="x11", GTK_A11Y="atspi", GSK_RENDERER="cairo", GIO_USE_VFS="local")
session=dbus.SessionBus()
session.get_object("org.a11y.Bus","/org/a11y/bus").GetAddress(dbus_interface="org.a11y.Bus")
gi.require_version("Gtk","4.0")
gi.require_version("GdkX11","4.0")
from gi.repository import Gtk,GLib,GdkX11
win=Gtk.Window(title="Search fixture")
box=Gtk.Box(orientation=Gtk.Orientation.VERTICAL)
fields=[Gtk.SearchEntry(),Gtk.Entry(),Gtk.PasswordEntry(),Gtk.SearchEntry()]
for w in fields:
    w.set_size_request(360,64)
    w.update_property([Gtk.AccessibleProperty.LABEL],["Search"])
    box.append(w)
win.set_child(box)
loop=GLib.MainLoop()
def respond(data):
    print("test",data,flush=True)
    return False
def command(*args):
    line=sys.stdin.readline().strip()
    if not line:
        loop.quit()
        return False
    if line=="value":
        respond(fields[0].get_text())
    else:
        fields[int(line)].grab_focus()
        GLib.timeout_add(60,respond,"ok")
    return True
GLib.io_add_watch(sys.stdin,GLib.IO_IN|GLib.IO_HUP,command)
win.present()
fields[0].grab_focus()
GLib.timeout_add(400,respond,os.environ["DBUS_SESSION_BUS_ADDRESS"]+" "+str(win.get_surface().get_xid()))
loop.run()
`)
	cmd.Stderr = os.Stderr
	stdin, e := cmd.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { stdin.Close(); cmd.Wait() }()
	scan := bufio.NewScanner(stdout)
	read := func() string {
		for scan.Scan() {
			if s, ok := strings.CutPrefix(scan.Text(), "test "); ok {
				return s
			}
		}
		t.Fatal("no GTK response")
		return ""
	}
	line := strings.Fields(read())
	if len(line) != 2 || !skyUnixBus(line[0]) {
		t.Fatal("missing test session")
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", line[0])
	id, e := strconv.ParseUint(line[1], 10, 32)
	if e != nil {
		t.Fatal(e)
	}
	if e := xproto.SetInputFocusChecked(c, xproto.InputFocusNone, xproto.Window(id), xproto.TimeCurrentTime).Check(); e != nil {
		t.Fatal(e)
	}
	send := func(s string) string {
		if _, e := stdin.Write([]byte(s + "\n")); e != nil {
			t.Fatal(e)
		}
		return read()
	}
	r := skyRequest{Type: "type_search", Text: "Café Été", X: 144. / 1024, Y: 32. / 768}
	if !p.arm() || p.preview(skyRequest{Type: "find", X: r.X, Y: r.Y}) {
		t.Fatal("Find in a non-browser application")
	}
	if !p.arm() || !p.preview(r) {
		t.Fatal("no search preview", p.focus, p.window, p.focusPID())
	}
	if send("3") != "ok" || p.apply(ctx, r) {
		t.Fatal("changed field received text")
	}
	for _, i := range []int{1, 2} {
		other := r
		other.Y = float64(32+i*64) / 768.
		if send(strconv.Itoa(i)) != "ok" || !p.arm() || p.preview(other) {
			t.Fatal("generic or password field", i)
		}
	}
	if send("0") != "ok" || !p.arm() || !p.preview(r) || !p.apply(ctx, r) || send("value") != r.Text {
		t.Fatal("literal insertion")
	}
	if p.apply(ctx, r) || !p.arm() || p.preview(r) {
		t.Fatal("replay or nonempty field")
	}
	t.Log("GTK search insertion verified on French layout, rejected password, generic input, focus switch and replay")
}
