//go:build !windows

//nolint:testpackage // Exercises unexported ensureSecureDir directly.
package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureSecureDirRejectsSymlinkAndFile(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}

	linkPath := filepath.Join(root, "link")
	if err := os.Symlink(realDir, linkPath); err != nil {
		t.Fatal(err)
	}

	if err := ensureSecureDir(linkPath); !errors.Is(err, errNotDirectory) {
		t.Fatalf("symlink: got %v, want %v", err, errNotDirectory)
	}

	filePath := filepath.Join(root, "file")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := ensureSecureDir(filePath); !errors.Is(err, errNotDirectory) {
		t.Fatalf("regular file: got %v, want %v", err, errNotDirectory)
	}

	if err := ensureSecureDir(realDir); err != nil {
		t.Fatalf("real 0700 dir: unexpected err %v", err)
	}
}
