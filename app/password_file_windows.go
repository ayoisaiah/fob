//go:build windows

package app

import (
	"os"

	"golang.org/x/sys/windows"

	"github.com/ayoisaiah/fob/internal/winacl"
)

func checkPasswordFilePermissions(path string, info os.FileInfo) error {
	if info.IsDir() {
		return errPassFileIsDir.Fmt(path)
	}

	sd, err := windows.GetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return errCheckPassFilePerms.Wrap(err)
	}

	if err := winacl.Check(sd); err != nil {
		return errPassFilePermsWin.Fmt(path).Wrap(err)
	}

	return nil
}
