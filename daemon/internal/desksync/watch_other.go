//go:build !linux && !windows

package desksync

// No folder watch here yet (macOS: kqueue holds a file descriptor per file, FSEvents needs cgo):
// the passes find the folder's changes.
func startWatch(string, watchSink) (fsWatch, error) { return nil, errNoWatch }
