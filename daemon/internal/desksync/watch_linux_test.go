//go:build linux

package desksync

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type watchRec struct {
	t      *testing.T
	got    chan string
	failed chan error
}

func newWatchRec(t *testing.T) *watchRec {
	return &watchRec{t: t, got: make(chan string, 4096), failed: make(chan error, 8)}
}

func (w *watchRec) sink() watchSink {
	return watchSink{
		changed: func(p string) { w.got <- p },
		failed:  func(err error) { w.failed <- err },
	}
}

// expect waits for p to be reported (other paths go by).
func (w *watchRec) expect(p string) {
	w.t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case got := <-w.got:
			if got == p {
				return
			}
		case err := <-w.failed:
			w.t.Fatalf("the watch failed waiting for %s: %v", p, err)
		case <-deadline:
			w.t.Fatalf("never reported: %s", p)
		}
	}
}

// none: nothing under p is reported for a while.
func (w *watchRec) none(p string) {
	w.t.Helper()
	deadline := time.After(400 * time.Millisecond)
	for {
		select {
		case got := <-w.got:
			if strings.HasPrefix(got, p) {
				w.t.Fatalf("reported: %s", got)
			}
		case <-deadline:
			return
		}
	}
}

func mustWrite(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The folder's watch on a real tree: create, modify, rename, delete, a new folder (with files
// already in it), a moved folder, an ignored one, and the folder itself going away.
func TestInotifyWatchSeesTheFolder(t *testing.T) {
	root := t.TempDir()
	at := func(p string) string { return filepath.Join(root, filepath.FromSlash(p)) }
	mustWrite(t, at("old/inner/x.md"), "x")
	rec := newWatchRec(t)
	w, err := startWatch(root, rec.sink())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	mustWrite(t, at("a.md"), "one")
	rec.expect(at("a.md"))

	f, err := os.OpenFile(at("a.md"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(" two")
	f.Close()
	rec.expect(at("a.md"))

	if err := os.Rename(at("a.md"), at("b.md")); err != nil {
		t.Fatal(err)
	}
	rec.expect(at("b.md"))

	if err := os.Remove(at("b.md")); err != nil {
		t.Fatal(err)
	}
	rec.expect(at("b.md"))

	// a new folder with a file put in it at once (before any watch could be on it)
	mustWrite(t, at("new/deep/f.md"), "f")
	rec.expect(at("new/deep/f.md"))
	// and later ones in it
	mustWrite(t, at("new/deep/g.md"), "g")
	rec.expect(at("new/deep/g.md"))

	// a folder moved inside the tree: what's written in it later comes with its new path
	if err := os.Rename(at("old"), at("moved")); err != nil {
		t.Fatal(err)
	}
	rec.expect(at("moved"))
	time.Sleep(rewalkAfter + 300*time.Millisecond)
	mustWrite(t, at("moved/inner/y.md"), "y")
	rec.expect(at("moved/inner/y.md"))

	// an ignored folder isn't watched inside
	if err := os.Mkdir(at("node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	mustWrite(t, at("node_modules/z.js"), "z")
	rec.none(at("node_modules") + string(filepath.Separator))

	// the folder itself goes away: the watch says it stopped
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-rec.failed:
		if !errors.Is(err, errRootGone) {
			t.Fatalf("failed with %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the folder went away, the watch didn't say")
	}
}

func TestInotifyWatchNeedsTheFolder(t *testing.T) {
	if _, err := startWatch(filepath.Join(t.TempDir(), "nope"), newWatchRec(t).sink()); err == nil {
		t.Fatal("a watch on a folder that isn't there")
	}
}
