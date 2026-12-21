//go:build windows

package app

import (
	"fmt"
	"os"
)

func checkPasswordFilePermissions(path string, info os.FileInfo) error {
	if info.IsDir() {
		return fmt.Errorf("password file %q is a directory", path)
	}

	return nil
}
