//go:build !windows

package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/internal/apperr"
)

var errInsecurePermissions = &apperr.Error{
	Message: "insecure directory permissions (must be 0700)",
}

func resolveVaultPath() (string, error) {
	return xdg.DataFile(filepath.Join(AppName, VaultFilename))
}

func ensureSecureDir(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		mode := info.Mode().Perm()
		if mode&0o077 != 0 {
			return errInsecurePermissions.WithCtx(map[string]any{
				"path":    path,
				"current": fmt.Sprintf("%#o", mode),
			})
		}

		return nil
	}

	if os.IsNotExist(err) {
		if mkdirErr := os.MkdirAll(path, privateDirMode); mkdirErr != nil {
			return errCreateConfigDir.WithCtx(path).Wrap(mkdirErr)
		}

		return nil
	}

	return errCheckConfigDir.WithCtx(path).Wrap(err)
}
