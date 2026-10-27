//go:build windows

package keychain

import (
	"log"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Default is the store nemd uses. On Windows: the Credential Manager, and when it refuses the key,
// a DPAPI-sealed file (current user) at file(account) — DPAPI is the same per-user protection the
// Credential Manager itself builds on.
func Default(file func(account string) (string, error)) Store {
	return &Fallback{Primary: System{}, Prot: dpapi{}, File: file, Logf: log.Printf}
}

// dpapi seals with CryptProtectData for the current user, no UI.
type dpapi struct{}

func (dpapi) Name() string { return "DPAPI" }

func (dpapi) Protect(plain, entropy []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(plain), nil, blob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return takeBlob(&out), nil
}

func (dpapi) Unprotect(sealed, entropy []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(sealed), nil, blob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return takeBlob(&out), nil
}

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

// takeBlob copies DPAPI's output and frees the memory DPAPI allocated for it.
func takeBlob(b *windows.DataBlob) []byte {
	if b.Data == nil {
		return nil
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
	return append([]byte(nil), unsafe.Slice(b.Data, b.Size)...)
}
