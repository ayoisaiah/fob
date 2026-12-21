package app //nolint:testpackage // Needs unexported scheduleClipboardClear hook.

import "time"

// Disable detached self-exec during tests: os.Executable() is app.test, which
// ignores __clear-clipboard and would recursively re-run the entire test suite.
func init() {
	scheduleClipboardClear = func(string, time.Duration) error {
		return nil
	}
}
