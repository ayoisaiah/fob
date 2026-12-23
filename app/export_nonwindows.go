//go:build !windows

package app

import "os"

func createExportFile(path string) (*os.File, error) {
	const exportMode = 0o600

	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, exportMode)
}
