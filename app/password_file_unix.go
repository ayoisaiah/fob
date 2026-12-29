//go:build !windows

package app

import (
	"fmt"
	"os"
)

const passwordFileMode = 0o600

func checkPasswordFilePermissions(path string, info os.FileInfo) error {
	if info.IsDir() {
		return fmt.Errorf("password file %q is a directory", path)
	}

	if perm := info.Mode().Perm(); perm != passwordFileMode {
		return fmt.Errorf(
			"password file %q has insecure permissions %04o (must be 0600)",
			path,
			perm,
		)
	}

	return nil
}
