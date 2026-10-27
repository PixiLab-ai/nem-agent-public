//go:build !windows

package keychain

// Default is the store nemd uses: the OS secret store as is (the Secret Service on Linux, the
// Keychain on macOS). No file fallback outside Windows.
func Default(_ func(account string) (string, error)) Store { return System{} }
