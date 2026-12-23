//go:build unix

package vault

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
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

	deadline := time.Now().Add(lockTimeout)

	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			}, nil
		}

		isBusy := errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
		isInterrupted := errors.Is(err, syscall.EINTR)

		if !isBusy && !isInterrupted {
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

		if isBusy {
			time.Sleep(min(lockRetryInterval, remaining))
		}
	}
}
