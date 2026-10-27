//go:build linux

package desksync

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

// inotifyWatch: inotify watches one folder, not what's under it. Every folder of the tree gets its
// own watch; a new folder gets one as it appears (and what was already put in it is reported);
// after folders move, the set is walked again (a moved folder's inner watches keep the old path).
type inotifyWatch struct {
	w    *fsnotify.Watcher
	root string
	sink watchSink
	dirs map[string]bool // the folders watched (the loop's goroutine, after the start)
	done chan struct{}
}

// rewalkAfter: the watches are walked again this long after folders moved or vanished.
const rewalkAfter = time.Second

func startWatch(root string, sink watchSink) (fsWatch, error) {
	w, err := fsnotify.NewBufferedWatcher(4096)
	if err != nil {
		return nil, err
	}
	x := &inotifyWatch{w: w, root: filepath.Clean(root), sink: sink, dirs: map[string]bool{}, done: make(chan struct{})}
	if err := x.addTree(x.root, false); err != nil {
		_ = w.Close()
		return nil, err
	}
	go x.loop()
	return x, nil
}

func (x *inotifyWatch) Close() error {
	err := x.w.Close()
	<-x.done
	return err
}

// errRootGone — the folder itself was removed or moved away.
var errRootGone = errors.New("the folder was removed or moved")

func (x *inotifyWatch) loop() {
	defer close(x.done)
	rewalk := time.NewTimer(time.Hour)
	rewalk.Stop()
	defer rewalk.Stop()
	for {
		select {
		case ev, ok := <-x.w.Events:
			if !ok {
				return
			}
			if err := x.event(ev, rewalk); err != nil {
				x.sink.failed(err)
				return
			}
		case err, ok := <-x.w.Errors:
			if !ok {
				return
			}
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				x.sink.changed("") // events were dropped: anything may have changed
				rewalk.Reset(rewalkAfter)
				continue
			}
			x.sink.failed(err)
			return
		case <-rewalk.C:
			if err := x.rewalk(); err != nil {
				x.sink.failed(err)
				return
			}
		}
	}
}

func (x *inotifyWatch) event(ev fsnotify.Event, rewalk *time.Timer) error {
	if ev.Name == x.root {
		if ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
			return errRootGone
		}
		return nil
	}
	x.sink.changed(ev.Name)
	if ev.Has(fsnotify.Create) {
		if info, err := os.Lstat(ev.Name); err == nil && info.IsDir() && !ignoredName(filepath.Base(ev.Name)) {
			// a new folder, or one moved in: watched now, and what's in it already is news too
			if err := x.addTree(ev.Name, true); err != nil {
				return err
			}
			rewalk.Reset(rewalkAfter)
		}
	}
	if (ev.Has(fsnotify.Rename) || ev.Has(fsnotify.Remove)) && x.dirs[ev.Name] {
		rewalk.Reset(rewalkAfter) // a watched folder moved or went: its inner watches are stale
	}
	return nil
}

// addTree watches dir and every folder under it that the passes walk (not the ignored ones, never
// through a link). report: each thing found under dir is news too (a folder that arrived full).
func (x *inotifyWatch) addTree(dir string, report bool) error {
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil // unreadable, or gone meanwhile
		}
		if p != x.root && ignoredName(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if report && p != dir {
			x.sink.changed(p)
		}
		if !d.IsDir() {
			return nil
		}
		if err := x.w.Add(p); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipDir // gone meanwhile
			}
			return err // the OS's limit on watches, most often: the passes only
		}
		x.dirs[p] = true
		return nil
	})
	if dir != x.root && errors.Is(err, fs.ErrNotExist) {
		return nil // a folder that came and went at once
	}
	return err
}

// rewalk sets the watches again from the tree as it is now: the watches of a moved folder's inner
// folders still carry its old path (and those of one moved out of the tree watch it elsewhere).
func (x *inotifyWatch) rewalk() error {
	for _, p := range x.w.WatchList() {
		if info, err := os.Lstat(p); err != nil || !info.IsDir() {
			_ = x.w.Remove(p)
		}
	}
	x.dirs = map[string]bool{}
	return x.addTree(x.root, false)
}
