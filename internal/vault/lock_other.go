//go:build !unix

package vault

import (
	"fmt"
	"os"
	"time"
)

func acquireFileLock(lockPath string) (func(), error) {
	deadline := time.Now().Add(5 * time.Second)
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = f.Close()
			return func() {
				_ = os.Remove(lockPath)
			}, nil
		}

		if !os.IsExist(err) || time.Now().After(deadline) {
			return nil, fmt.Errorf("failed to lock vault: %w", err)
		}

		time.Sleep(25 * time.Millisecond)
	}
}
