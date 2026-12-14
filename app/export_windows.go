package app

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/ayoisaiah/fob/internal/winacl"
)

func createExportTemp(dir string) (*os.File, error) {
	path := filepath.Join(dir, ".fob-export-"+rand.Text())

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}

	attrs, err := winacl.Attributes(false)
	if err != nil {
		return nil, err
	}

	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0,
		attrs,
		windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("create private export: %w", err)
	}

	file := os.NewFile(uintptr(handle), path)
	// Some filesystems ignore security descriptors. Check before writing secrets.
	sd, err := windows.GetSecurityInfo(
		handle,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION,
	)
	if err == nil {
		err = winacl.Check(sd)
	}

	if err != nil {
		_ = file.Close()
		_ = os.Remove(path)

		return nil, fmt.Errorf("check export permissions: %w", err)
	}

	return file, nil
}
