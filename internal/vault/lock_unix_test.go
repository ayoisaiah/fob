//go:build unix

//nolint:testpackage // Adjust lockTimeout and lockRetryInterval to keep lock tests fast.
package vault

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestAcquireFileLockTimeout(t *testing.T) {
	prevTimeout, prevRetry := lockTimeout, lockRetryInterval
	lockTimeout = 150 * time.Millisecond
	lockRetryInterval = 20 * time.Millisecond

	t.Cleanup(func() {
		lockTimeout = prevTimeout
		lockRetryInterval = prevRetry
	})

	lockPath := filepath.Join(t.TempDir(), "vault.enc.lock")

	unlock, err := acquireFileLock(lockPath)
	if err != nil {
		t.Fatalf("first acquireFileLock: %v", err)
	}
	defer unlock()

	if _, err := acquireFileLock(lockPath); !errors.Is(err, ErrVaultBusy) {
		t.Fatalf("expected ErrVaultBusy while locked, got %v", err)
	}
}

func TestAcquireFileLockSucceedsAfterRelease(t *testing.T) {
	prevTimeout, prevRetry := lockTimeout, lockRetryInterval
	lockTimeout = 500 * time.Millisecond
	lockRetryInterval = 20 * time.Millisecond

	t.Cleanup(func() {
		lockTimeout = prevTimeout
		lockRetryInterval = prevRetry
	})

	lockPath := filepath.Join(t.TempDir(), "vault.enc.lock")

	unlock, err := acquireFileLock(lockPath)
	if err != nil {
		t.Fatalf("first acquireFileLock: %v", err)
	}

	released := make(chan struct{})
	go func() {
		defer close(released)

		time.Sleep(60 * time.Millisecond)
		unlock()
	}()

	unlock2, err := acquireFileLock(lockPath)

	<-released

	if err != nil {
		t.Fatalf("expected acquireFileLock to succeed after release, got %v", err)
	}

	unlock2()
}
