//go:build !windows

package config

import (
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
)

func resolveVaultPath() (string, error) {
	return filepath.Join(xdg.DataHome, AppName, VaultFilename), nil
}

// EnsureVaultDir creates the vault directory with private permissions if missing
// and validates its permissions.
func EnsureVaultDir(path string) error {
	return ensureSecureDir(path)
}

func checkSecureDir(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}

	if err != nil {
		return errCheckConfigDir.Wrap(err)
	}

	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errNotDirectory.Fmt(path)
	}

	mode := info.Mode().Perm()
	if mode&0o077 != 0 {
		return errInsecurePermissions.Fmt(path, mode)
	}

	return nil
}

func ensureSecureDir(path string) error {
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return errNotDirectory.Fmt(path)
		}

		mode := info.Mode().Perm()
		if mode&0o077 != 0 {
			return errInsecurePermissions.Fmt(path, mode)
		}

		return nil
	}

	if os.IsNotExist(err) {
		if mkdirErr := os.MkdirAll(path, privateDirMode); mkdirErr != nil {
			return errCreateConfigDir.Wrap(mkdirErr)
		}

		return nil
	}

	return errCheckConfigDir.Wrap(err)
}
