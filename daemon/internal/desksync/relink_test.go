package desksync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// again is the same folder and the same desk with an engine that remembers nothing: a folder
// linked again (the State lost, or — before the State followed a renamed folder — a new path).
func (r *rig) again() *rig {
	r.t.Helper()
	st, err := LoadState(filepath.Join(r.t.TempDir(), "desk-c-1.json"), "c-1", r.root)
	if err != nil {
		r.t.Fatal(err)
	}
	n := &rig{t: r.t, desk: r.desk, root: r.root, trash: r.t.TempDir(), ctx: r.ctx}
	n.eng = New(Options{
		Root: r.root, Companion: "c-1", Device: "test box", Remote: r.desk, Fetch: r.desk.fetch, State: st,
		Trash: n.trash, Rate: 1000, Burst: 1000,
	})
	return n
}

func (r *rig) allConflictCopies() []string {
	var out []string
	_ = filepath.WalkDir(r.root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.Contains(d.Name(), "(conflict from ") {
			out = append(out, d.Name())
		}
		return nil
	})
	return out
}

// picturesNobodyCanCompare puts on her desk the two kinds of blob whose bytes never equal their
// row's sha: a picture the CDN re-compresses, and a blob kept by reference (its sha is its URL's).
func picturesNobodyCanCompare(r *rig) {
	r.desk.herBlob("/images/photo.png", []byte("original png bytes"))
	row := r.desk.live("/images/photo.png")
	row.f.Mime = "image/png"
	r.desk.herBlob("/audio/song.mp3", []byte("the song's bytes"))
	ref := r.desk.live("/audio/song.mp3")
	r.desk.mu.Lock()
	r.desk.cdnOverride = map[string][]byte{row.f.URL: []byte("smaller png"), row.f.URL + "?nemini-v=" + row.f.SHA256[:16]: []byte("smaller png")}
	ref.f.SHA256 = hexSHA([]byte(ref.f.URL)) // by reference: the URL's sha, not the bytes'
	r.desk.mu.Unlock()
	r.desk.herText("/images/photo.vis.md", "## Image\nwhat it shows")
}

// A folder linked again holds her files already. Until 0.1.0-alpha.7 every picture and every
// by-reference blob in it became a conflict copy (their bytes can't equal their sha), and each
// copy went up as a new file: a desk of 3,000 files doubled. Now they are compared with her
// version as it downloads, and adopted.
func TestLinkedAgainAdoptsWhatCantBeCompared(t *testing.T) {
	r := newRig(t)
	picturesNobodyCanCompare(r)
	r.pass()
	if !r.eng.s.Entries["/audio/song.mp3"].byRef(r.desk) {
		t.Fatal("the song isn't by reference in this test")
	}
	n := r.again()
	calls := len(r.desk.calls)
	n.pass()
	n.pass()
	if c := n.allConflictCopies(); len(c) != 0 {
		t.Fatalf("conflict copies of her own files: %v", c)
	}
	if got := r.desk.calls[calls:]; len(got) != 0 {
		t.Fatalf("a folder linked again sent something up: %v", got)
	}
	for _, p := range []string{"/images/photo.png", "/audio/song.mp3", "/images/photo.vis.md"} {
		if en := n.eng.s.Entries[p]; en == nil || en.Missing != "" || en.LocalSHA == "" {
			t.Errorf("%s isn't adopted: %+v", p, en)
		}
	}
	if s, _ := n.read("/images/photo.png"); s != "smaller png" {
		t.Errorf("the picture changed: %q", s)
	}
}

// A file in the folder that really differs from hers, with nothing the two sides ever agreed on:
// hers takes the path, the folder's is kept beside it — and stays in the folder. Nothing says the
// human meant it for her desk.
func TestLinkedAgainKeepsADifferentFileHereOnly(t *testing.T) {
	r := newRig(t)
	picturesNobodyCanCompare(r)
	r.write("/images/photo.png", "another picture altogether")
	calls := len(r.desk.calls)
	r.pass()
	r.pass()
	c := r.allConflictCopies()
	if len(c) != 1 || !strings.HasPrefix(c[0], "photo (conflict from test box ") {
		t.Fatalf("conflict copies: %v", c)
	}
	if s, _ := r.read("/images/photo.png"); s != "smaller png" {
		t.Fatalf("her picture didn't take the path: %q", s)
	}
	if s, _ := r.read("/images/" + c[0]); s != "another picture altogether" {
		t.Fatalf("the folder's version wasn't kept: %q", s)
	}
	if got := r.desk.calls[calls:]; len(got) != 0 {
		t.Fatalf("the copy went up: %v", got)
	}
	// the human renames it: now it is theirs to send
	if err := os.Rename(r.local("/images/"+c[0]), r.local("/images/mine.png")); err != nil {
		t.Fatal(err)
	}
	r.pass()
	if !r.called("put /images/mine.png") {
		t.Fatalf("the renamed copy didn't go up: %v", r.desk.calls[calls:])
	}
}

// One of her own system files with other bytes in the folder: no copy beside it (it would go up
// as a new file) — the folder's version goes to the local trash and hers comes back.
func TestLinkedAgainHerOwnFileGetsNoCopy(t *testing.T) {
	r := newRig(t)
	r.desk.herBlob("/avatar.png", []byte("her face"))
	r.write("/avatar.png", "someone else's face")
	r.pass()
	r.pass()
	if c := r.allConflictCopies(); len(c) != 0 {
		t.Fatalf("a conflict copy of her avatar: %v", c)
	}
	if s, _ := r.read("/avatar.png"); s != "her face" {
		t.Fatalf("avatar: %q", s)
	}
	found := false
	_ = filepath.WalkDir(r.trash, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "avatar.png" {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatal("the folder's version isn't in the local trash")
	}
}

// A first download cut short and taken up again: what already came down stays as it is — nothing
// downloaded twice, nothing kept as a conflict copy.
func TestFirstDownloadTakenUpAgain(t *testing.T) {
	r := newRig(t)
	picturesNobodyCanCompare(r)
	r.pass()
	// as if nemd had stopped before the first download was marked done
	r.eng.s.Ready, r.eng.s.Cursor = false, 0
	r.desk.mu.Lock()
	for u := range r.desk.cdnOverride {
		r.desk.failDL[u] = true // a second download would fail loudly
	}
	r.desk.mu.Unlock()
	calls := len(r.desk.calls)
	r.pass()
	if c := r.allConflictCopies(); len(c) != 0 {
		t.Fatalf("conflict copies: %v", c)
	}
	if en := r.eng.s.Entries["/images/photo.png"]; en == nil || en.Missing != "" {
		t.Fatalf("the picture was downloaded again: %+v", en)
	}
	if got := r.desk.calls[calls:]; len(got) != 0 {
		t.Fatalf("something went up: %v", got)
	}
}

// The State follows a folder the human renamed or moved; a second folder beside the first starts
// fresh.
func TestStateFollowsARenamedFolder(t *testing.T) {
	base := t.TempDir()
	old, moved := filepath.Join(base, "Desk"), filepath.Join(base, "Their computer")
	if err := os.Mkdir(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Claim(old, "c-1", "https://nemini.test"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "desk-c-1.json")
	st, _ := LoadState(file, "c-1", old)
	st.Ready, st.Cursor = true, 42
	st.Entries["/a.md"] = &Entry{UUID: "u1", Kind: "text", SHA: "x", LocalSHA: "x"}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	// a copy made beside it while the first is still there: another folder
	other := filepath.Join(base, "copy")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Claim(other, "c-1", "https://nemini.test"); err != nil {
		t.Fatal(err)
	}
	if got, _ := LoadState(file, "c-1", other); got.Ready || len(got.Entries) != 0 {
		t.Fatalf("a second folder took the first one's state: %+v", got)
	}
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState(file, "c-1", moved)
	if err != nil || !got.Ready || got.Cursor != 42 || got.Entries["/a.md"] == nil || got.Root != moved {
		t.Fatalf("the state didn't follow the renamed folder: %+v %v", got, err)
	}
	// a folder that is there but isn't hers (no marker): fresh
	plain := filepath.Join(base, "plain")
	_ = os.Mkdir(plain, 0o755)
	if got, _ := LoadState(file, "c-1", plain); got.Ready {
		t.Fatal("an unmarked folder took the state")
	}
	if got, _ := LoadState(file, "c-2", moved); got.Ready {
		t.Fatal("another companion took the state")
	}
}
