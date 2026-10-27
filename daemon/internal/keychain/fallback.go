package keychain

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Protector seals a secret so only the current OS user can open it again (DPAPI on Windows).
type Protector interface {
	Name() string
	Protect(plain, entropy []byte) ([]byte, error)
	Unprotect(sealed, entropy []byte) ([]byte, error)
}

// Fallback is the OS secret store with a sealed file behind it, for machines whose store refuses
// to keep the key (seen on Windows: the Credential Manager said no while the rest of the app
// worked). Reads try the store first, then the file. A key the store accepts removes any older
// file. Delete clears both. The file holds only the Protector's output, never the key in clear.
type Fallback struct {
	Primary Store
	Prot    Protector
	File    func(account string) (string, error) // where an account's sealed key lives
	Logf    func(format string, args ...any)

	readLogged sync.Once
}

// Get returns the key from the OS store, else from the sealed file, else ErrNotFound (or the
// store's own error when it failed and there is no file either).
func (f *Fallback) Get(account string) (string, error) {
	v, perr := f.Primary.Get(account)
	if perr == nil {
		return v, nil
	}
	v, ferr := f.readFile(account)
	switch {
	case ferr == nil:
		f.readLogged.Do(func() {
			f.logf("nemd: keychain: the key comes from the %s file (the OS store answered: %v)", f.Prot.Name(), perr)
		})
		return v, nil
	case errors.Is(ferr, ErrNotFound):
		return "", perr
	default:
		return "", ferr
	}
}

// Set stores the key in the OS store; if the store refuses, in the sealed file.
func (f *Fallback) Set(account, secret string) error {
	perr := f.Primary.Set(account, secret)
	if perr == nil {
		_, _ = f.removeFile(account) // the store holds it now: no older copy lingers in a file
		return nil
	}
	path, err := f.File(account)
	if err != nil {
		return fmt.Errorf("%w (no place for a %s file either: %v)", perr, f.Prot.Name(), err)
	}
	sealed, err := f.Prot.Protect([]byte(secret), entropy(account))
	if err != nil {
		return fmt.Errorf("%w (%s refused too: %v)", perr, f.Prot.Name(), err)
	}
	if err := writePrivate(path, sealed); err != nil {
		return fmt.Errorf("%w (the %s file couldn't be written: %v)", perr, f.Prot.Name(), err)
	}
	f.logf("nemd: keychain: the OS store refused the key (%v); stored with %s in %s", perr, f.Prot.Name(), path)
	return nil
}

// Delete removes the key from the OS store and the sealed file; nothing stored is fine. When the
// key lived in the file and the store errors, the file's removal stands: the store refused this
// machine's key in the first place.
func (f *Fallback) Delete(account string) error {
	perr := f.Primary.Delete(account)
	if errors.Is(perr, ErrNotFound) {
		perr = nil
	}
	removed, ferr := f.removeFile(account)
	if ferr != nil {
		return ferr
	}
	if perr != nil && removed {
		return nil
	}
	return perr
}

func (f *Fallback) readFile(account string) (string, error) {
	path, err := f.File(account)
	if err != nil {
		return "", err
	}
	sealed, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("keychain: %s: %w", path, err)
	}
	plain, err := f.Prot.Unprotect(sealed, entropy(account))
	if err != nil {
		return "", fmt.Errorf("keychain: the %s file %s can't be opened: %v", f.Prot.Name(), path, err)
	}
	if len(plain) == 0 {
		return "", fmt.Errorf("keychain: the %s file %s is empty", f.Prot.Name(), path)
	}
	return string(plain), nil
}

// removeFile deletes the account's sealed file: removed = there was one.
func (f *Fallback) removeFile(account string) (bool, error) {
	path, err := f.File(account)
	if err != nil {
		return false, err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("keychain: %s: %w", path, err)
	}
	return true, nil
}

func (f *Fallback) logf(format string, args ...any) {
	if f.Logf != nil {
		f.Logf(format, args...)
	}
}

// entropy ties a sealed key to its entry: a file copied onto another account's name won't open.
func entropy(account string) []byte { return []byte(service + "\x00" + account) }

// FileStem names an account's sealed-key file: "key-" + the account with anything outside
// [A-Za-z0-9.-] replaced (a site's host may carry a ":port").
func FileStem(account string) string {
	return "key-" + strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			return r
		}
		return '_'
	}, account)
}

// writePrivate writes data to path, readable by the owner only, through a temporary file so a
// crash never leaves half a key.
func writePrivate(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".key-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // a no-op once renamed
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
