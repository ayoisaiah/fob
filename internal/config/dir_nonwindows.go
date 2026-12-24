//go:build !windows

package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
)

var (
	errInsecurePermissions = errors.New("insecure directory permissions (must be 0700)")
	errNotDirectory        = errors.New("config path is not a directory")
)

func resolveVaultPath() (string, error) {
	return xdg.DataFile(filepath.Join(AppName, VaultFilename))
}

func ensureSecureDir(path string) error {
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%w: %s", errNotDirectory, path)
		}

		mode := info.Mode().Perm()
		if mode&0o077 != 0 {
			return fmt.Errorf("%w: %s is %#o", errInsecurePermissions, path, mode)
		}

		return nil
	}

	if os.IsNotExist(err) {
		if mkdirErr := os.MkdirAll(path, privateDirMode); mkdirErr != nil {
			return fmt.Errorf("%w: %w", errCreateConfigDir, mkdirErr)
		}

		return nil
	}

	return fmt.Errorf("%w: %w", errCheckConfigDir, err)
}
