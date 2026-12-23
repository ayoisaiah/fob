//go:build windows

package vault

import (
	"errors"
	"fmt"
	"os"
	"time"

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
	deadline := time.Now().Add(lockTimeout)

	for {
		var ol windows.Overlapped
		// Windows automatically releases LockFileEx locks if the owning process exits or crashes.
		err = windows.LockFileEx(
			h,
			windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
			0,
			1,
			0,
			&ol,
		)
		if err == nil {
			return func() {
				var unlockOL windows.Overlapped

				_ = windows.UnlockFileEx(h, 0, 1, 0, &unlockOL)
				_ = f.Close()
			}, nil
		}

		if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			_ = f.Close()
			return nil, fmt.Errorf("failed to lock vault file %s: %w", lockPath, err)
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			_ = f.Close()

			return nil, fmt.Errorf(
				"%w (%s): wait for other fob processes to finish and retry: %w",
				ErrVaultBusy,
				lockPath,
				err,
			)
		}

		time.Sleep(min(lockRetryInterval, remaining))
	}
}
