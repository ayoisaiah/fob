//go:build darwin || linux

//nolint:testpackage // Test unexported osKeychain command runner and Linux D-Bus helpers.
package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeFakeScript(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "fake-kc.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatalf("write fake script: %v", err)
	}

	return path
}

func TestCmdRunnerTimeoutAndSlowNotice(t *testing.T) {
	slowScript := writeFakeScript(t, "sleep 2")

	var warn bytes.Buffer

	runner := cmdRunner{
		timeout:   120 * time.Millisecond,
		waitDelay: 50 * time.Millisecond,
		slowDelay: 25 * time.Millisecond,
		warn:      &warn,
	}

	SetKeychainQuiet(false)

	_, _, err := runner.run(slowScript, "")
	if !errors.Is(err, ErrKeychainTimeout) {
		t.Fatalf("expected ErrKeychainTimeout, got %v", err)
	}

	if !strings.Contains(warn.String(), "Waiting for the system keychain.") {
		t.Fatalf("expected slow notice on stderr, got %q", warn.String())
	}

	// Quiet mode suppresses the notice (used inside the TUI).
	warn.Reset()
	SetKeychainQuiet(true)
	t.Cleanup(func() { SetKeychainQuiet(false) })

	_, _, err = runner.run(slowScript, "")
	if !errors.Is(err, ErrKeychainTimeout) {
		t.Fatalf("expected ErrKeychainTimeout in quiet mode, got %v", err)
	}

	if warn.Len() != 0 {
		t.Fatalf("expected no notice in quiet mode, got %q", warn.String())
	}
}

func TestOSKeychainFakeScripts(t *testing.T) {
	t.Parallel()

	notFoundCode := "1"
	if runtime.GOOS == "darwin" {
		notFoundCode = "44"
	}

	t.Run("not found with harmless stderr warning", func(t *testing.T) {
		t.Parallel()

		script := writeFakeScript(
			t,
			"echo 'WARNING: harmless desktop notice' >&2\nexit "+notFoundCode,
		)
		kc := osKeychain{bin: script}

		if _, err := kc.Get("fob/test/slot"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected os.ErrNotExist, got %v", err)
		}
	})

	t.Run("failing command returns unavailable", func(t *testing.T) {
		t.Parallel()

		script := writeFakeScript(t, "echo 'boom' >&2\nexit 2")
		kc := osKeychain{bin: script}

		if _, err := kc.Get("fob/test/slot"); !errors.Is(err, ErrKeychainUnavailable) {
			t.Fatalf("expected ErrKeychainUnavailable, got %v", err)
		}

		if err := kc.Set("fob/test/slot", bytes.Repeat([]byte{1}, dekLen)); !errors.Is(
			err,
			ErrKeychainUnavailable,
		) {
			t.Fatalf("expected ErrKeychainUnavailable on Set, got %v", err)
		}

		if err := kc.Delete("fob/test/slot"); !errors.Is(err, ErrKeychainUnavailable) {
			t.Fatalf("expected ErrKeychainUnavailable on Delete, got %v", err)
		}
	})

	if runtime.GOOS == "darwin" {
		t.Run("darwin delete not found succeeds", func(t *testing.T) {
			t.Parallel()

			script := writeFakeScript(t, "exit 44")
			kc := osKeychain{bin: script}

			if err := kc.Delete("fob/test/slot"); err != nil {
				t.Fatalf("expected nil on exit 44 delete, got %v", err)
			}
		})
	}

	if runtime.GOOS == "linux" {
		t.Run("linux dbus error on exit 1 returns unavailable", func(t *testing.T) {
			t.Parallel()

			script := writeFakeScript(t, "echo 'Cannot autolaunch D-Bus without X11' >&2\nexit 1")
			kc := osKeychain{bin: script}

			if _, err := kc.Get("fob/test/slot"); !errors.Is(err, ErrKeychainUnavailable) {
				t.Fatalf("expected ErrKeychainUnavailable on D-Bus error, got %v", err)
			}
		})
	}

	t.Run("decodeKeychainHex rejects invalid input", func(t *testing.T) {
		t.Parallel()

		if _, err := decodeKeychainHex([]byte("not-hex\n")); err == nil {
			t.Fatal("expected error for invalid hex")
		}

		got, err := decodeKeychainHex([]byte("  00ff  \n"))
		if err != nil || !bytes.Equal(got, []byte{0x00, 0xff}) {
			t.Fatalf("unexpected decode result: %x, %v", got, err)
		}
	})
}

func TestHasDBusSessionFallback(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux-only")
	}

	runtimeDir := t.TempDir()
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	if hasDBusSession() {
		t.Fatal("expected false when bus socket does not exist")
	}

	busPath := filepath.Join(runtimeDir, "bus")
	if err := os.WriteFile(busPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if !hasDBusSession() {
		t.Fatal("expected true when $XDG_RUNTIME_DIR/bus exists")
	}
}
