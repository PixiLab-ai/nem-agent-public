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
	for i, op := range []string{"click", "scroll_up", "scroll_down"} {
		r := skyRequest{Type: op, X: .25, Y: .5}
		if !driver.arm() || !driver.preview(r) || !driver.apply(ctx, r) {
			t.Fatalf("gesture failed %s", op)
		}
		if driver.apply(ctx, r) {
			t.Fatal("input replayed")
		}
		ev, e := c.WaitForEvent()
		press, ok := ev.(xproto.ButtonPressEvent)
		if e != nil || !ok || press.RootX != 256 || press.RootY != 384 || press.Detail != []xproto.Button{1, 4, 5}[i] {
			t.Fatalf("wrong press: %v %v", ev, e)
		}
		ev, e = c.WaitForEvent()
		release, ok := ev.(xproto.ButtonReleaseEvent)
		if e != nil || !ok || release.Detail != press.Detail {
			t.Fatalf("wrong release: %v", ev)
		}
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
	if ev, _ := c.PollForEvent(); ev != nil {
		t.Fatal("extra input", ev)
	}
}
