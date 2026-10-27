package desksync

// The folder's watch: the OS tells nemd as soon as something in the folder changes, so a file the
// human saves goes up a few seconds later instead of at the next pass (up to 15 s while they're at
// the computer, minutes otherwise). An event only means "look now": the passes stay what keeps
// both sides in step, because the OS can drop events (an overflow, a network drive, a system
// without a watch) and a pass finds every change anyway.
//
//   - Linux: inotify, one watch per folder (fsnotify), set again as folders come, go and move.
//   - Windows: one recursive ReadDirectoryChangesW on the root. A handle on every folder would
//     stop the human from renaming or moving any folder that has folders in it.
//   - macOS and the rest: none yet, the passes only. kqueue holds a file descriptor per file, and
//     FSEvents needs cgo, which nemd is built without.
//
// The engine's own writing (her files coming down, conflict copies, the trash) makes events too.
// They're told apart with what the engine already keeps: a path whose size and mtime are what the
// State agreed on, or that the State no longer has, starts no pass.

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

const (
	// watchSettle is added to the quiet window a pass checks (quietText, quietBlob), so the pass an
	// event starts finds the file settled
	watchSettle = 500 * time.Millisecond
	// watchRetry: a watch the OS refused is asked for again after this long (logged once)
	watchRetry = 10 * time.Minute
	// fireEvery: the debouncer looks for due paths at most this often (a big copy is thousands)
	fireEvery = 250 * time.Millisecond
)

var errNoWatch = errors.New("desksync: no folder watch on this system")

// fsWatch is the OS's watch on the folder while it runs.
type fsWatch interface{ Close() error }

// watchSink is what a watch calls: changed with each path that changed (absolute; "" when the OS
// dropped events, so anything may have), failed when it stopped working.
type watchSink struct {
	changed func(abs string)
	failed  func(err error)
}

// --- the debouncer ---------------------------------------------------------------------------

// debouncer holds each changed path until it has been quiet for its window: a file still being
// written keeps moving its own deadline, and the other paths don't wait for it.
type debouncer struct {
	mu      sync.Mutex
	due     map[string]time.Time
	timer   *time.Timer
	armedAt time.Time // when the timer fires; zero when it isn't set
	ready   chan struct{}
}

func newDebouncer() *debouncer {
	return &debouncer{due: map[string]time.Time{}, ready: make(chan struct{}, 1)}
}

// touch: p changed now, and is due once it has been quiet for quiet.
func (d *debouncer) touch(p string, quiet time.Duration) {
	at := time.Now().Add(quiet)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.due[p] = at
	if d.armedAt.IsZero() || at.Before(d.armedAt) {
		d.arm(at)
	}
}

// arm sets the timer for at (mu held).
func (d *debouncer) arm(at time.Time) {
	d.armedAt = at
	if d.timer == nil {
		d.timer = time.AfterFunc(time.Until(at), d.fire)
	} else {
		d.timer.Reset(time.Until(at))
	}
}

func (d *debouncer) fire() {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	d.armedAt = time.Time{}
	var next time.Time
	due := false
	for _, at := range d.due {
		switch {
		case !at.After(now):
			due = true
		case next.IsZero() || at.Before(next):
			next = at
		}
	}
	if due {
		select {
		case d.ready <- struct{}{}:
		default:
		}
	}
	if !next.IsZero() {
		if soonest := now.Add(fireEvery); next.Before(soonest) {
			next = soonest
		}
		d.arm(next)
	}
}

// take hands over the paths due now (and forgets them).
func (d *debouncer) take() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	var out []string
	for p, at := range d.due {
		if !at.After(now) {
			out = append(out, p)
			delete(d.due, p)
		}
	}
	return out
}

// --- the engine's side -----------------------------------------------------------------------

// onChange — the watch saw abs change. It's looked at once it has been quiet as long as a pass
// wants (longer for a big file).
func (e *Engine) onChange(abs string) {
	if abs == "" {
		e.deb.touch("", 0)
		return
	}
	rel, err := filepath.Rel(e.o.Root, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return
	}
	p := "/" + filepath.ToSlash(rel)
	if ignored(p) {
		return
	}
	quiet := quietText
	if info, err := os.Lstat(abs); err == nil && info.Mode().IsRegular() && info.Size() > textMax {
		quiet = quietBlob
	}
	e.deb.touch(p, quiet+watchSettle)
}

// changedHere — one of these paths changed in a way a pass would act on. Run's goroutine only
// (it reads the State, between passes).
func (e *Engine) changedHere(paths []string) bool {
	for _, p := range paths {
		if p == "" || e.localChange(p) {
			return true
		}
	}
	return false
}

// localChange — p in the folder isn't what the folder and her desk last agreed on. The engine's
// own writes are: her file that came down has the size and mtime the State keeps, and what it
// moved to the trash or removed is gone from the State too.
func (e *Engine) localChange(p string) bool {
	local, ok := e.localPath(p)
	if !ok {
		return false
	}
	en := e.s.Entries[p]
	info, err := os.Lstat(local)
	switch {
	case err != nil:
		return en != nil && en.Missing == "" // known here, now gone: a delete or a move
	case info.IsDir():
		return en == nil && !strings.HasPrefix(path.Base(p), ".") // a new folder (a new dot-folder stays here)
	case !info.Mode().IsRegular():
		return false // a link is never sent
	case en == nil:
		if strings.HasPrefix(path.Base(p), ".") {
			return false // a new dot-file stays here
		}
	case en.Missing != "":
		return false // her file that didn't come down: the retries look after it
	case info.Size() == en.Size && info.ModTime().UnixNano() == en.MTime:
		return false // what they agreed on: her file landing here, most often
	}
	sig := fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
	return e.s.LocalOnly[p] != sig && e.s.RoomWait[p] != sig // refused before and unchanged since: no
}

// watch starts the OS's watch on the folder once a pass found it there. Without one (none on this
// system, the OS refused it) the passes still find every change, only later.
func (e *Engine) watch() {
	if e.fw != nil {
		if !e.fwLost.Load() {
			return
		}
		e.unwatch()
	}
	if !e.fwFailed.IsZero() && time.Since(e.fwFailed) < watchRetry {
		return
	}
	fw, err := startWatch(e.o.Root, watchSink{changed: e.onChange, failed: e.watchLost})
	if err != nil {
		e.fwFailed = time.Now()
		if !e.fwLogged {
			e.fwLogged = true
			if errors.Is(err, errNoWatch) {
				log.Printf("nemd: desk: no folder watch on this system: changes are found by the passes")
			} else {
				log.Printf("nemd: desk: can't watch the folder (%v): changes are found by the passes", err)
			}
		}
		return
	}
	e.fw, e.fwFailed = fw, time.Time{}
	e.fwLost.Store(false)
}

// unwatch stops the folder's watch, if one runs.
func (e *Engine) unwatch() {
	if e.fw != nil {
		_ = e.fw.Close()
		e.fw = nil
	}
}

// watchLost — the watch stopped (the folder went away, the OS gave up): a pass now says what's
// up, and the next pass that goes through starts the watch again.
func (e *Engine) watchLost(err error) {
	if e.fwLost.CompareAndSwap(false, true) {
		log.Printf("nemd: desk: the folder watch stopped (%v): changes are found by the passes until it's back", err)
	}
	e.deb.touch("", 0)
}

// sleep waits for the next pass: its time, a poke, or (events: the last pass went through) a
// change in the folder that isn't the engine's own. False when ctx ended.
func (e *Engine) sleep(ctx context.Context, wait time.Duration, events bool) bool {
	t := time.NewTimer(wait)
	defer t.Stop()
	var ready chan struct{} // nil: never ready
	if events {
		ready = e.deb.ready
	}
	for {
		select {
		case <-ctx.Done():
			return false
		case <-e.poke:
			return true
		case <-t.C:
			return true
		case <-ready:
			if e.changedHere(e.deb.take()) {
				return true
			}
		}
	}
}

// parseNotify reads ReadDirectoryChangesW's FILE_NOTIFY_INFORMATION records: the names that
// changed, relative to the watched folder (with Windows' separators). Here, not in the Windows
// file, so it's tested everywhere.
func parseNotify(buf []byte) []string {
	var out []string
	for off := 0; off+12 <= len(buf); {
		next := int(binary.LittleEndian.Uint32(buf[off:]))
		n := int(binary.LittleEndian.Uint32(buf[off+8:]))
		if start := off + 12; n%2 == 0 && start+n <= len(buf) {
			u := make([]uint16, n/2)
			for i := range u {
				u[i] = binary.LittleEndian.Uint16(buf[start+2*i:])
			}
			out = append(out, string(utf16.Decode(u)))
		}
		if next <= 0 {
			break
		}
		off += next
	}
	return out
}
