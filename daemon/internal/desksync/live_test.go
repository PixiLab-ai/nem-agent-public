package desksync

// A live run against a real site, off unless NEM_DESK_LIVE=1: the engine on a folder and its state
// (NEM_DESK_ROOT, NEM_DESK_STATE — copies, never a folder in use), a picture uploaded the way the
// app's window does it, then moved. It prints what each pass did; it is a tool for looking, and it
// writes one test picture to the companion's desk, which it deletes at the end.
//
//	NEM_DESK_LIVE=1 NEM_DESK_BASE=… NEM_DESK_KEY=… NEM_DESK_COMPANION=… NEM_DESK_ROOT=… NEM_DESK_STATE=… \
//	  go test -run TestLiveDesk -v -timeout 20m ./internal/desksync/

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PixiLab-ai/nem-agent/daemon/internal/api"
)

func liveConflicts(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.Contains(d.Name(), "(conflict from") {
			rel, _ := filepath.Rel(root, p)
			out = append(out, rel)
		}
		return nil
	})
	return out
}

func TestLiveDesk(t *testing.T) {
	if os.Getenv("NEM_DESK_LIVE") != "1" {
		t.Skip("NEM_DESK_LIVE=1 runs it")
	}
	base, key, comp := os.Getenv("NEM_DESK_BASE"), os.Getenv("NEM_DESK_KEY"), os.Getenv("NEM_DESK_COMPANION")
	root, stateFile := os.Getenv("NEM_DESK_ROOT"), os.Getenv("NEM_DESK_STATE")
	if base == "" || key == "" || comp == "" || root == "" || stateFile == "" {
		t.Fatal("NEM_DESK_BASE, _KEY, _COMPANION, _ROOT and _STATE are needed")
	}
	ctx := context.Background()
	ua := api.UserAgent("0.0.0-live")
	cl := api.New(base, key, ua)
	dl := &http.Client{Timeout: 5 * time.Minute}
	st, err := LoadState(stateFile, comp, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("state: ready=%v cursor=%d entries=%d", st.Ready, st.Cursor, len(st.Entries))
	eng := New(Options{
		Root: root, Companion: comp, Device: "live test", Remote: cl, State: st, Trash: t.TempDir(), Rate: 4, Burst: 40,
		Fetch: func(ctx context.Context, url string, max int64, into *os.File) (string, int64, error) {
			return api.Download(ctx, dl, url, ua, max, into)
		},
	})
	pass := func(what string) {
		t.Helper()
		before := st.Cursor
		if err := eng.pass(ctx); err != nil {
			t.Fatalf("pass (%s): %v", what, err)
		}
		t.Logf("pass after %s: cursor %d → %d, status %s, conflicts %v", what, before, st.Cursor, eng.Status().State, liveConflicts(root))
	}
	// the app window's own calls: the same key, the window's User-Agent
	web := func(method, path string, in any) map[string]any {
		t.Helper()
		var body io.Reader
		if in != nil {
			raw, _ := json.Marshal(in)
			body = bytes.NewReader(raw)
		}
		req, _ := http.NewRequestWithContext(ctx, method, base+api.Prefix+"/companions/"+comp+"/desktop"+path, body)
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("User-Agent", "NeminiDesktop/0.0.0-live "+ua)
		req.Header.Set("Content-Type", "application/json")
		res, err := (&http.Client{Timeout: 3 * time.Minute}).Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		if d, ok := out["data"].(map[string]any); ok {
			out = d
		}
		if res.StatusCode != 200 {
			t.Fatalf("%s %s: HTTP %d %s", method, path, res.StatusCode, raw)
		}
		return out
	}
	feed := func(since int64) {
		t.Helper()
		page, err := cl.DeskChanges(ctx, comp, since, 200)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range page.Items {
			sha := it.SHA256
			if len(sha) > 10 {
				sha = sha[:10]
			}
			t.Logf("  feed seq=%d rev=%d %s %s sha=%s byref=%v deleted=%v origin=%s uuid=%.8s", it.Seq, it.Rev, it.Kind, it.Path, sha, it.ByReference(), it.Deleted, it.Origin, it.UUID)
		}
	}

	pass("catching up")
	pass("nothing")

	// a picture nobody has: noise
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	for i := range img.Pix {
		img.Pix[i] = byte(rng.Intn(256))
	}
	for i := 0; i < 96; i++ {
		img.Set(i, i, color.RGBA{255, 0, 0, 255})
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	name := fmt.Sprintf("zz-sync-test-%d.png", time.Now().Unix())
	c0 := st.Cursor
	up := web("POST", "/import", map[string]any{"name": name, "mime": "image/png", "body_b64": base64.StdEncoding.EncodeToString(buf.Bytes()), "wait_vision": true})
	f, _ := up["file"].(map[string]any)
	p, _ := f["path"].(string)
	t.Logf("uploaded %d bytes as %s, twin %v", buf.Len(), p, up["twin"])
	feed(c0)
	pass("the upload")
	time.Sleep(20 * time.Second)
	feed(c0)
	pass("20 s later")

	// her tidy: the picture moves (the window's key moves it as the human; the feed is the same)
	to := "/zz-sync-test/" + name
	c1 := st.Cursor
	web("POST", "/mkdir", map[string]any{"path": "/zz-sync-test"})
	web("POST", "/mv", map[string]any{"from": p, "to": to})
	feed(c1)
	pass("the move")
	pass("one more")
	for _, lp := range []string{p, to, strings.TrimSuffix(p, ".png") + ".vis.md", strings.TrimSuffix(to, ".png") + ".vis.md"} {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(lp)))
		t.Logf("  local %s: %v", lp, err == nil)
	}

	// clean up her desk
	req, _ := http.NewRequestWithContext(ctx, "DELETE", base+api.Prefix+"/companions/"+comp+"/desktop/file?path=/zz-sync-test", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("User-Agent", "NeminiDesktop/0.0.0-live "+ua)
	if res, err := http.DefaultClient.Do(req); err == nil {
		t.Logf("clean-up: HTTP %d", res.StatusCode)
		res.Body.Close()
	}
	pass("the clean-up")
}

// The same folder linked again with no memory of it (a renamed folder is a new path): what the
// first download does with the files already there. Nothing is sent: coldStart only reads.
func TestLiveRelink(t *testing.T) {
	if os.Getenv("NEM_DESK_LIVE") != "1" {
		t.Skip("NEM_DESK_LIVE=1 runs it")
	}
	base, key, comp, root := os.Getenv("NEM_DESK_BASE"), os.Getenv("NEM_DESK_KEY"), os.Getenv("NEM_DESK_COMPANION"), os.Getenv("NEM_DESK_ROOT")
	ctx := context.Background()
	ua := api.UserAgent("0.0.0-live")
	dl := &http.Client{Timeout: 5 * time.Minute}
	st, err := LoadState(filepath.Join(t.TempDir(), "fresh.json"), comp, root)
	if err != nil {
		t.Fatal(err)
	}
	eng := New(Options{
		Root: root, Companion: comp, Device: "live test", Remote: api.New(base, key, ua), State: st, Trash: t.TempDir(), Rate: 4, Burst: 40,
		Fetch: func(ctx context.Context, url string, max int64, into *os.File) (string, int64, error) {
			return api.Download(ctx, dl, url, ua, max, into)
		},
	})
	if err := eng.coldStart(ctx); err != nil {
		t.Fatal(err)
	}
	c := liveConflicts(root)
	t.Logf("linked again: %d entries, %d conflict copies", len(st.Entries), len(c))
	for i, p := range c {
		if i < 12 {
			t.Logf("  %s", p)
		}
	}
}
