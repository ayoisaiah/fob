//go:build windows

package vault

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func acquireFileLock(lockPath string) (func(), error) {
	const lockMode = 0o600

	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, lockMode)
	if err != nil {
		return nil, fmt.Errorf(
			"failed to open vault lock file %s (check permissions on the vault directory): %w",
			lockPath,
			err,
		)
	}

	h := windows.Handle(f.Fd())

	var ol windows.Overlapped
	// Windows automatically releases LockFileEx locks if the owning process exits or crashes.
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &ol); err != nil {
		_ = f.Close()

		return nil, fmt.Errorf(
			"failed to lock vault (%s): wait for other fob processes to finish and retry: %w",
			lockPath,
			err,
		)
	}

	return func() {
		var unlockOL windows.Overlapped

		_ = windows.UnlockFileEx(h, 0, 1, 0, &unlockOL)
		_ = f.Close()
	}, nil
}
