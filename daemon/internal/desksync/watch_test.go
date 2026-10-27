package desksync

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/PixiLab-ai/nem-agent/daemon/internal/api"
)

func waitReady(t *testing.T, d *debouncer, within time.Duration) {
	t.Helper()
	select {
	case <-d.ready:
	case <-time.After(within):
		t.Fatal("the debouncer never fired")
	}
}

// Each path waits for its own quiet window; a path that keeps changing doesn't hold the others.
func TestDebouncerWaitsForEachPathToBeQuiet(t *testing.T) {
	d := newDebouncer()
	start := time.Now()
	d.touch("/a", 50*time.Millisecond)
	d.touch("/b", 400*time.Millisecond)
	if got := d.take(); len(got) != 0 {
		t.Fatalf("due at once: %v", got)
	}
	waitReady(t, d, time.Second)
	if got := d.take(); len(got) != 1 || got[0] != "/a" {
		t.Fatalf("first due: %v", got)
	}
	// /b keeps being written: it stays pending until it has been quiet
	for i := 0; i < 5; i++ {
		time.Sleep(100 * time.Millisecond)
		d.touch("/b", 400*time.Millisecond)
	}
	last := time.Now()
	waitReady(t, d, 2*time.Second)
	got := d.take()
	if len(got) != 1 || got[0] != "/b" {
		t.Fatalf("second due: %v", got)
	}
	if quiet := time.Since(last); quiet < 400*time.Millisecond {
		t.Fatalf("/b came due %v after its last change", quiet)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("too slow")
	}
}

func TestDebouncerTakesEveryDuePathAtOnce(t *testing.T) {
	d := newDebouncer()
	for i := 0; i < 1000; i++ {
		d.touch(fmt.Sprintf("/f%d", i), 30*time.Millisecond)
	}
	waitReady(t, d, time.Second)
	time.Sleep(20 * time.Millisecond)
	if got := d.take(); len(got) != 1000 {
		t.Fatalf("took %d of 1000", len(got))
	}
	if got := d.take(); len(got) != 0 {
		t.Fatalf("took twice: %d", len(got))
	}
}

// notifyRecord is one FILE_NOTIFY_INFORMATION, as Windows lays it out.
func notifyRecord(action uint32, name string, last bool) []byte {
	u := utf16.Encode([]rune(name))
	size := 12 + 2*len(u)
	size = (size + 3) &^ 3 // DWORD-aligned
	b := make([]byte, size)
	if !last {
		binary.LittleEndian.PutUint32(b[0:], uint32(size))
	}
	binary.LittleEndian.PutUint32(b[4:], action)
	binary.LittleEndian.PutUint32(b[8:], uint32(2*len(u)))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[12+2*i:], c)
	}
	return b
}

func TestParseNotify(t *testing.T) {
	buf := append(notifyRecord(1, "a.txt", false), notifyRecord(4, `notes\café 1.md`, false)...)
	buf = append(buf, notifyRecord(5, `notes\café 2.md`, true)...)
	got := parseNotify(buf)
	want := []string{"a.txt", `notes\café 1.md`, `notes\café 2.md`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
	// a short or broken buffer reads what it can, never past its end
	if got := parseNotify(buf[:7]); len(got) != 0 {
		t.Fatalf("short: %q", got)
	}
	bad := notifyRecord(1, "x", true)
	binary.LittleEndian.PutUint32(bad[8:], 4000)
	if got := parseNotify(bad); len(got) != 0 {
		t.Fatalf("bad length: %q", got)
	}
}

// What the engine wrote itself (her files coming down) starts no pass; what the human did does.
func TestLocalChangeTellsTheEnginesOwnWritesApart(t *testing.T) {
	r := newRig(t)
	r.desk.herText("/notes/a.md", "hello")
	r.desk.herBlob("/images/p.png", []byte{0x89, 'P', 'N', 'G', 0, 1, 2})
	r.desk.herText("/personality.md", "# me")
	r.pass()
	for _, p := range []string{"/notes/a.md", "/images/p.png", "/personality.md", "/notes", "/images"} {
		if r.eng.localChange(p) {
			t.Errorf("her file that came down reads as a change: %s", p)
		}
	}
	if r.eng.localChange("/nothing.md") {
		t.Error("a path nobody has reads as a change")
	}
	r.write("/notes/a.md", "edited here")
	r.write("/new.md", "new here")
	r.write("/.hidden", "stays here")
	if err := os.Remove(r.local("/images/p.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(r.local("/folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(r.local("/.dotfolder"), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{
		"/notes/a.md": true, "/new.md": true, "/images/p.png": true, "/folder": true,
		"/.hidden": false, "/.dotfolder": false, "/personality.md": false,
	} {
		if got := r.eng.localChange(p); got != want {
			t.Errorf("%s: change %v, want %v", p, got, want)
		}
	}
	// refused before and unchanged since: nothing to do
	info, _ := os.Stat(r.local("/new.md"))
	r.eng.s.LocalOnly["/new.md"] = fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
	if r.eng.localChange("/new.md") {
		t.Error("a file the desk refused, unchanged since, reads as a change")
	}
	if !r.eng.changedHere([]string{"/personality.md", ""}) {
		t.Error("lost events must start a pass")
	}
	if r.eng.changedHere([]string{"/personality.md", "/notes"}) {
		t.Error("nothing changed, yet a pass")
	}
}

// The watch's events go to the debouncer with the window a pass waits for; the engine's temp
// files, ignored names and anything outside the folder never do.
func TestOnChangeFiltersAndPicksTheWindow(t *testing.T) {
	r := newRig(t)
	big := r.local("/big.bin")
	if err := os.WriteFile(big, make([]byte, textMax+1), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	r.eng.onChange(r.local("/notes/a.md"))
	r.eng.onChange(big)
	for _, p := range []string{"/" + tmpPrefix + "123", "/.git/index", "/x.md~", "/" + MarkerName} {
		r.eng.onChange(r.local(p))
	}
	r.eng.onChange(filepath.Dir(r.root))
	r.eng.onChange(r.root)
	r.eng.deb.mu.Lock()
	defer r.eng.deb.mu.Unlock()
	var got []string
	for p := range r.eng.deb.due {
		got = append(got, p)
	}
	sort.Strings(got)
	if strings.Join(got, "|") != "/big.bin|/notes/a.md" {
		t.Fatalf("pending: %v", got)
	}
	if w := r.eng.deb.due["/notes/a.md"].Sub(now); w < quietText || w > quietText+watchSettle+time.Second {
		t.Fatalf("a text file waits %v", w)
	}
	if w := r.eng.deb.due["/big.bin"].Sub(now); w < quietBlob {
		t.Fatalf("a big file waits %v", w)
	}
}

// countingDesk counts the passes (each starts with her changes).
type countingDesk struct {
	*fakeDesk
	pulls atomic.Int64
}

func (d *countingDesk) DeskChanges(ctx context.Context, c string, since int64, limit int) (*api.DeskChanges, error) {
	d.pulls.Add(1)
	return d.fakeDesk.DeskChanges(ctx, c, since, limit)
}

// With the watch on, a file saved in the folder goes up within seconds, not at the next pass; her
// files coming down start no pass of their own.
func TestWatchSendsASaveWithinSeconds(t *testing.T) {
	if w, err := startWatch(t.TempDir(), watchSink{changed: func(string) {}, failed: func(error) {}}); errors.Is(err, errNoWatch) {
		t.Skip("no folder watch on this system")
	} else if err != nil {
		t.Fatalf("watch: %v", err)
	} else {
		_ = w.Close()
	}
	r := newRig(t)
	r.desk.herText("/notes/a.md", "hello")
	r.desk.herText("/b.md", "bee")
	r.desk.herBlob("/images/p.png", []byte{0x89, 'P', 'N', 'G', 0, 1, 2})
	cd := &countingDesk{fakeDesk: r.desk}
	eng := New(Options{
		Root: r.root, Companion: "c-1", Device: "test box", Remote: cd, Fetch: r.desk.fetch, State: r.eng.s,
		Trash: r.trash, Rate: 1000, Burst: 1000, Interval: func() time.Duration { return time.Hour },
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { eng.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	until := func(what string, within time.Duration, ok func() bool) time.Duration {
		t.Helper()
		start := time.Now()
		for !ok() {
			if time.Since(start) > within {
				t.Fatalf("%s: not after %v", what, within)
			}
			time.Sleep(20 * time.Millisecond)
		}
		return time.Since(start)
	}
	until("the first pass", 5*time.Second, func() bool { return eng.Status().State == "up_to_date" })
	time.Sleep(200 * time.Millisecond) // the watch starts right after the pass
	// she writes, her files come down while the watch runs: their events are the engine's own,
	// no pass follows
	r.desk.herText("/c.md", "sea")
	r.desk.herBlob("/images/q.png", []byte{0x89, 'P', 'N', 'G', 9, 9})
	before := cd.pulls.Load()
	eng.Poke()
	until("her new files coming down", 5*time.Second, func() bool {
		_, c := r.read("/c.md")
		_, q := r.read("/images/q.png")
		return c && q && cd.pulls.Load() > before
	})
	time.Sleep(200 * time.Millisecond)
	pulls := cd.pulls.Load()
	time.Sleep(quietText + watchSettle + time.Second)
	if n := cd.pulls.Load(); n != pulls {
		t.Fatalf("her files coming down started %d passes", n-pulls)
	}
	// the human saves a file and edits another: both go up a few seconds later
	if err := os.WriteFile(r.local("/new.md"), []byte("new here"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.local("/b.md"), []byte("edited here"), 0o644); err != nil {
		t.Fatal(err)
	}
	took := until("the save going up", quietText+watchSettle+3*time.Second, func() bool {
		n, b := r.desk.live("/new.md"), r.desk.live("/b.md")
		return n != nil && b != nil && b.text == "edited here"
	})
	if took < quietText {
		t.Fatalf("went up after %v, inside the quiet window", took)
	}
	// a delete too
	if err := os.Remove(r.local("/notes/a.md")); err != nil {
		t.Fatal(err)
	}
	until("the delete going up", quietText+watchSettle+3*time.Second, func() bool { return r.desk.live("/notes/a.md") == nil })
}
