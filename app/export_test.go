package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestExportCreatesExclusively(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "backup.fob")
	if err := writeExport(path, []byte("first"), false); err != nil {
		t.Fatal(err)
	}
	// Another process may have written the file since the destination check.
	if err := writeExport(path, []byte("second"), false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected file exists, got %v", err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != "first" {
		t.Fatalf("unexpected overwrite: %v", err)
	}
}
