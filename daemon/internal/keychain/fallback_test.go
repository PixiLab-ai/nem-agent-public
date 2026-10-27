package keychain

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// refusing is an OS store that says no to everything, like the Credential Manager on the machine
// that prompted the fallback.
type refusing struct{ err error }

func (r refusing) Get(string) (string, error) { return "", r.err }
func (r refusing) Set(string, string) error   { return r.err }
func (r refusing) Delete(string) error        { return r.err }

// fakeProt seals as "sealed|<entropy b64>|<plain b64>" and refuses another entropy, like DPAPI.
type fakeProt struct{}

func (fakeProt) Name() string { return "FAKE" }

func (fakeProt) Protect(plain, entropy []byte) ([]byte, error) {
	return []byte("sealed|" + base64.StdEncoding.EncodeToString(entropy) + "|" + base64.StdEncoding.EncodeToString(plain)), nil
}

func (fakeProt) Unprotect(sealed, entropy []byte) ([]byte, error) {
	parts := strings.Split(string(sealed), "|")
	if len(parts) != 3 || parts[0] != "sealed" || parts[1] != base64.StdEncoding.EncodeToString(entropy) {
		return nil, errors.New("the data is invalid")
	}
	return base64.StdEncoding.DecodeString(parts[2])
}

const (
	acct   = "example.test:8443"
	secret = "swm_test_secret_value"
)

func newFallback(t *testing.T, primary Store) (*Fallback, string, *[]string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "nem-agent", FileStem(acct)+".dpapi")
	var logs []string
	f := &Fallback{
		Primary: primary,
		Prot:    fakeProt{},
		File:    func(a string) (string, error) { return filepath.Join(dir, "nem-agent", FileStem(a)+".dpapi"), nil },
		Logf:    func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) },
	}
	return f, path, &logs
}

func TestFallbackStoreAccepts(t *testing.T) {
	mem := NewMemory()
	f, path, logs := newFallback(t, mem)
	if err := f.Set(acct, secret); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a file was written although the store took the key: %v", err)
	}
	if v, err := f.Get(acct); err != nil || v != secret {
		t.Fatalf("Get = %q, %v", v, err)
	}
	if len(*logs) != 0 {
		t.Fatalf("logged without a fallback: %q", *logs)
	}
}

func TestFallbackStoreRefuses(t *testing.T) {
	refusal := errors.New("A specified logon session does not exist.")
	f, path, logs := newFallback(t, refusing{refusal})
	if err := f.Set(acct, secret); err != nil {
		t.Fatalf("Set: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no sealed file: %v", err)
	}
	if bytes.Contains(b, []byte(secret)) {
		t.Fatal("the key is in the file in clear")
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
			t.Fatalf("file mode %v, want 0600", st.Mode().Perm())
		}
	}
	if v, err := f.Get(acct); err != nil || v != secret {
		t.Fatalf("Get = %q, %v", v, err)
	}
	joined := strings.Join(*logs, "\n")
	if !strings.Contains(joined, "stored with FAKE in "+path) || !strings.Contains(joined, refusal.Error()) {
		t.Fatalf("log lacks the refusal / the file: %q", joined)
	}
	if strings.Contains(joined, secret) {
		t.Fatal("the key reached the log")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".key-*")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestFallbackSealedForItsAccount(t *testing.T) {
	f, path, _ := newFallback(t, refusing{ErrNotFound})
	if err := f.Set(acct, secret); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(path), FileStem("other.test")+".dpapi")
	if err := os.Rename(path, other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get("other.test"); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("a key copied onto another account opened: %v", err)
	}
}

func TestFallbackStoreAcceptsLaterRemovesFile(t *testing.T) {
	f, path, _ := newFallback(t, refusing{errors.New("refused")})
	if err := f.Set(acct, secret); err != nil {
		t.Fatal(err)
	}
	f.Primary = NewMemory() // the store works again
	if err := f.Set(acct, "swm_newer"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the older sealed file lingers: %v", err)
	}
	if v, _ := f.Get(acct); v != "swm_newer" {
		t.Fatalf("Get = %q", v)
	}
}

func TestFallbackDeleteClearsBoth(t *testing.T) {
	mem := NewMemory()
	f, path, _ := newFallback(t, refusing{errors.New("refused")})
	if err := f.Set(acct, secret); err != nil { // → the file
		t.Fatal(err)
	}
	_ = mem.Set(acct, secret) // and the store, as if it had held one before
	f.Primary = mem
	if err := f.Delete(acct); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := mem.Get(acct); !errors.Is(err, ErrNotFound) {
		t.Fatalf("store still holds it: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file still there: %v", err)
	}
	if _, err := f.Get(acct); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
	if err := f.Delete(acct); err != nil {
		t.Fatalf("Delete of nothing: %v", err)
	}
}

func TestFallbackDeleteWithRefusingStore(t *testing.T) {
	refusal := errors.New("refused")
	f, path, _ := newFallback(t, refusing{refusal})
	if err := f.Set(acct, secret); err != nil {
		t.Fatal(err)
	}
	if err := f.Delete(acct); err != nil { // the key lived in the file: removing it is the delete
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file still there: %v", err)
	}
	if err := f.Delete(acct); !errors.Is(err, refusal) { // no file: the store's error stands
		t.Fatalf("Delete without a file = %v, want the store's error", err)
	}
}

func TestFallbackCorruptFile(t *testing.T) {
	f, path, _ := newFallback(t, refusing{ErrNotFound})
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not a sealed key"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := f.Get(acct)
	if err == nil || errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "can't be opened") {
		t.Fatalf("Get on a corrupt file = %v, want a clean error naming the file", err)
	}
}

func TestFallbackNothingStored(t *testing.T) {
	f, _, _ := newFallback(t, NewMemory())
	if _, err := f.Get(acct); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get = %v, want ErrNotFound", err)
	}
	refusal := errors.New("store unavailable")
	f2, _, _ := newFallback(t, refusing{refusal})
	if _, err := f2.Get(acct); !errors.Is(err, refusal) { // no file: the store's own error, for the status line
		t.Fatalf("Get = %v, want the store's error", err)
	}
}

func TestFileStem(t *testing.T) {
	for in, want := range map[string]string{
		"nemini.ai":        "key-nemini.ai",
		"127.0.0.1:8080":   "key-127.0.0.1_8080",
		"a/b\\c":           "key-a_b_c",
		"dev-site.example": "key-dev-site.example",
	} {
		if got := FileStem(in); got != want {
			t.Errorf("FileStem(%q) = %q, want %q", in, got, want)
		}
	}
}
