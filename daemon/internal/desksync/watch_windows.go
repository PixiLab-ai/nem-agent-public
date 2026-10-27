//go:build windows

package desksync

import (
	"errors"
	"path/filepath"
	"sync"

	"golang.org/x/sys/windows"
)

// winWatch is one ReadDirectoryChangesW on the root, for everything under it. Only the root is
// held open, so the human can still rename and move the folders inside it (a handle on a folder
// stops Windows from renaming the folders above it).
type winWatch struct {
	h, ev, stop windows.Handle
	done        chan struct{}
	once        sync.Once
}

const notifyMask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
	windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE | windows.FILE_NOTIFY_CHANGE_CREATION

func startWatch(root string, sink watchSink) (fsWatch, error) {
	root = filepath.Clean(root)
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, err
	}
	w := &winWatch{h: h, done: make(chan struct{})}
	if w.ev, err = windows.CreateEvent(nil, 1, 0, nil); err == nil {
		w.stop, err = windows.CreateEvent(nil, 1, 0, nil)
	}
	if err != nil {
		w.closeHandles()
		return nil, err
	}
	// the buffer and the OVERLAPPED stay with the read in flight until it's over (the loop waits
	// for it, cancelled or not, before it ends)
	buf := make([]byte, 64<<10) // 64 KiB: the most a network folder takes
	ov := &windows.Overlapped{HEvent: w.ev}
	if err := w.read(buf, ov); err != nil {
		w.closeHandles()
		return nil, err
	}
	go w.loop(root, sink, buf, ov)
	return w, nil
}

// read asks for the next changes, in the background.
func (w *winWatch) read(buf []byte, ov *windows.Overlapped) error {
	if err := windows.ResetEvent(w.ev); err != nil {
		return err
	}
	err := windows.ReadDirectoryChanges(w.h, &buf[0], uint32(len(buf)), true, notifyMask, nil, ov, 0)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		return nil
	}
	return err
}

func (w *winWatch) loop(root string, sink watchSink, buf []byte, ov *windows.Overlapped) {
	defer close(w.done)
	for {
		i, err := windows.WaitForMultipleObjects([]windows.Handle{w.ev, w.stop}, false, windows.INFINITE)
		if err != nil || i != windows.WAIT_OBJECT_0 {
			w.cancel(ov)
			if err != nil {
				sink.failed(err)
			}
			return // stopped
		}
		var n uint32
		err = windows.GetOverlappedResult(w.h, ov, &n, false)
		switch {
		case errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR), err == nil && n == 0:
			sink.changed("") // too much at once, the OS kept no list: anything may have changed
		case err != nil:
			sink.failed(err) // the folder went away, most often
			return
		default:
			for _, name := range parseNotify(buf[:n]) {
				sink.changed(filepath.Join(root, name))
			}
		}
		if err := w.read(buf, ov); err != nil {
			sink.failed(err)
			return
		}
	}
}

// cancel ends the read in flight and waits until it is over.
func (w *winWatch) cancel(ov *windows.Overlapped) {
	if windows.CancelIoEx(w.h, ov) == nil {
		var n uint32
		_ = windows.GetOverlappedResult(w.h, ov, &n, true)
	}
}

// Close stops the loop, then lets go of the folder (the handles are closed only here, once the
// loop is done with them).
func (w *winWatch) Close() error {
	w.once.Do(func() {
		_ = windows.SetEvent(w.stop)
		<-w.done
		w.closeHandles()
	})
	return nil
}

func (w *winWatch) closeHandles() {
	for _, h := range []windows.Handle{w.h, w.ev, w.stop} {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
	}
}
