//go:build unix

package vault

import (
	"errors"
	"os"
	"syscall"
	"time"
)

func acquireFileLock(lockPath string) (func(), error) {
	const lockMode = 0o600

	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, lockMode)
	if err != nil {
		return nil, errOpenLockFile.Fmt(lockPath).Wrap(err)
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
			return nil, errLockVaultFile.Fmt(lockPath).Wrap(err)
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			_ = f.Close()

			return nil, ErrVaultBusy.Wrap(
				errVaultBusyPath.Wrap(err),
			)
		}

		if isBusy {
			time.Sleep(min(lockRetryInterval, remaining))
		}
	}
}
