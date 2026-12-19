//go:build unix

package vault

import (
	"fmt"
	"os"
	"syscall"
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

	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()

		return nil, fmt.Errorf(
			"failed to lock vault (%s): wait for other fob processes to finish and retry: %w",
			lockPath,
			err,
		)
	}

	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
