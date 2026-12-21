//go:build windows

package app

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"

	"github.com/ayoisaiah/fob/internal/winacl"
)

func checkPasswordFilePermissions(path string, info os.FileInfo) error {
	if info.IsDir() {
		return fmt.Errorf("password file %q is a directory", path)
	}

	sd, err := windows.GetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return fmt.Errorf("check password file permissions: %w", err)
	}

	if err := winacl.Check(sd); err != nil {
		return fmt.Errorf("password file %q has insecure permissions: %w", path, err)
	}

	return nil
}
