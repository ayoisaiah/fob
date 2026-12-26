//go:build fob_e2e

package app

// Keep the CLI test binary from overwriting the desktop clipboard.
func init() {
	writeClipboard = func(string) error { return errClipboardWrite }
}
