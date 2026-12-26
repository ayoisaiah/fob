package app //nolint:testpackage // Needs unexported clipboard hooks.

import "time"

// Disable detached self-exec during tests: os.Executable() is app.test, which
// ignores __clear-clipboard and would recursively re-run the entire test suite.
func init() {
	writeClipboard = func(string) error { return errClipboardWrite }
	scheduleClipboardClear = func(string, time.Duration) error {
		return nil
	}
}
