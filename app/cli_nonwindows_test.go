//go:build !windows

package app_test

import (
	"os"
	"testing"
)

func exportTestDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func assertPrivateExport(t *testing.T, path string) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o600 || info.Size() <= 8 {
		t.Fatalf("expected a private, nonempty export at %s", path)
	}
}
