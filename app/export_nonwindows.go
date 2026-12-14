//go:build !windows

package app

import "os"

func createExportTemp(dir string) (*os.File, error) {
	return os.CreateTemp(dir, ".fob-export-*")
}
