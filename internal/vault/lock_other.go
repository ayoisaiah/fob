//go:build !unix && !windows

package vault

import (
	"fmt"
	"os"
	"time"
)

const (
	lockTimeout      = 5 * time.Second
	lockMode         = 0o600
	lockPollInterval = 25 * time.Millisecond
)

func acquireFileLock(lockPath string) (func(), error) {
	deadline := time.Now().Add(lockTimeout)

	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, lockMode)
		if err == nil {
			_ = f.Close()

			return func() {
				_ = os.Remove(lockPath)
			}, nil
		}

		if !os.IsExist(err) {
			return nil, fmt.Errorf(
				"failed to lock vault (%s) (check permissions on the vault directory): %w",
				lockPath,
				err,
			)
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf(
				"failed to lock vault (%s): if no other fob process is running, remove the stale lock file and retry: %w",
				lockPath,
				err,
			)
		}

		time.Sleep(lockPollInterval)
	}
}
