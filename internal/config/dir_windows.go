package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
	"golang.org/x/sys/windows"

	"github.com/ayoisaiah/fob/internal/winacl"
)

// xdg.DataFile would create the directory with inherited permissions.
func resolveVaultPath() (string, error) {
	if !filepath.IsAbs(xdg.DataHome) {
		return "", errors.New("missing absolute data directory")
	}

	return filepath.Join(xdg.DataHome, AppName, VaultFilename), nil
}

func ensureSecureDir(path string) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, privateDirMode); err != nil {
		return fmt.Errorf("%w: %w", errCreateConfigDir, err)
	}

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("%w: %w", errCheckConfigDir, err)
	}

	attrs, err := winacl.Attributes(true)
	if err != nil {
		return fmt.Errorf("%w: %w", errCreateConfigDir, err)
	}

	if err := windows.CreateDirectory(name, attrs); err != nil &&
		!errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return fmt.Errorf("%w: %w", errCreateConfigDir, err)
	}

	flags, err := windows.GetFileAttributes(name)
	if err != nil {
		return fmt.Errorf("%w: %w", errCheckConfigDir, err)
	}

	if flags&windows.FILE_ATTRIBUTE_DIRECTORY == 0 ||
		flags&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("expected a private vault directory at %q", path)
	}

	sd, err := windows.GetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return fmt.Errorf("%w: %w", errCheckConfigDir, err)
	}

	if err := winacl.Check(sd); err != nil {
		return fmt.Errorf("check vault directory %q: %w", path, err)
	}

	return nil
}
