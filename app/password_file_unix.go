//go:build !windows

package app

import (
	"os"
)

const passwordFileMode = 0o600

func checkPasswordFilePermissions(path string, info os.FileInfo) error {
	if info.IsDir() {
		return errPassFileIsDir.Fmt(path)
	}

	if perm := info.Mode().Perm(); perm != passwordFileMode {
		return errPassFilePermsUnix.Fmt(path, perm)
	}

	return nil
}
