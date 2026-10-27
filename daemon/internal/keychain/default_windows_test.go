//go:build windows

package keychain

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"
)

// The real DPAPI, on a real Windows (CI's runner): a sealed key opens with its own entropy only,
// and the fallback round-trips through it when the Credential Manager refuses.
func TestDPAPISealsForThisUserAndEntropy(t *testing.T) {
	plain := []byte("swm_not-a-real-key")
	sealed, err := dpapi{}.Protect(plain, entropy("example.test"))
	if err != nil {
		t.Fatalf("protect: %v", err)
	}
	if bytes.Contains(sealed, plain) {
		t.Fatal("the sealed bytes carry the key in clear")
	}
	got, err := dpapi{}.Unprotect(sealed, entropy("example.test"))
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("unprotect: %q, %v", got, err)
	}
	if _, err := (dpapi{}).Unprotect(sealed, entropy("other.test")); err == nil {
		t.Fatal("a key sealed for one site opened for another")
	}
}

func TestFallbackWithRealDPAPI(t *testing.T) {
	dir := t.TempDir()
	f := &Fallback{
		Primary: refusing{errors.New("Not enough memory resources are available to process this command.")},
		Prot:    dpapi{},
		File:    func(a string) (string, error) { return filepath.Join(dir, FileStem(a)+".dpapi"), nil },
		Logf:    t.Logf,
	}
	if err := f.Set("example.test", "swm_not-a-real-key"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if v, err := f.Get("example.test"); err != nil || v != "swm_not-a-real-key" {
		t.Fatalf("get: %q, %v", v, err)
	}
	if err := f.Delete("example.test"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := f.Get("example.test"); err == nil {
		t.Fatal("the key is still there after delete")
	}
}
