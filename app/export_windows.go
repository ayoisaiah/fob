package app

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/ayoisaiah/fob/internal/winacl"
)

func createExportFile(path string) (*os.File, error) {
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

	if err != nil && !isFATVolume(handle) {
		_ = file.Close()
		_ = os.Remove(path)

		return nil, fmt.Errorf("check export permissions: %w", err)
	}

	return file, nil
}

// FAT and exFAT have no per-file ACLs. Keep failing closed on unknown volumes.
func isFATVolume(handle windows.Handle) bool {
	var (
		flags uint32
		name  [windows.MAX_PATH + 1]uint16
	)

	err := windows.GetVolumeInformationByHandle(
		handle,
		nil,
		0,
		nil,
		nil,
		&flags,
		&name[0],
		uint32(len(name)),
	)
	if err != nil || flags&windows.FILE_PERSISTENT_ACLS != 0 {
		return false
	}

	switch strings.ToUpper(windows.UTF16ToString(name[:])) {
	case "FAT", "FAT32", "EXFAT":
		return true
	default:
		return false
	}
}
