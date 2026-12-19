//go:build integration

//nolint:testpackage // Exercise unexported platform clipboard helpers.
package app

import (
	"testing"
)

func TestClipboardIntegration(t *testing.T) {
	const want = "fob-clip-test-123456"

	if err := writePlatformClipboard(want); err != nil {
		t.Fatalf("writePlatformClipboard failed: %v", err)
	}

	if got := readPlatformClipboard(); got != want {
		t.Fatalf("readPlatformClipboard() = %q, want %q", got, want)
	}

	if err := writePlatformClipboard(""); err != nil {
		t.Fatalf("clearing clipboard failed: %v", err)
	}

	if got := readPlatformClipboard(); got != "" {
		t.Fatalf("expected empty clipboard after clear, got %q", got)
	}
}
