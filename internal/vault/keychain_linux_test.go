//nolint:testpackage // Exercise the Linux command runner and D-Bus detection.
package vault

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSecretToolLookupErrors(t *testing.T) {
	t.Parallel()

	for _, msg := range []string{"Cannot autolaunch D-Bus without X11", "secret-tool: Permission denied", "secret-tool: Accès refusé"} {
		script := writeFakeScript(t, "echo '"+msg+"' >&2\nexit 1")

		kc := osKeychain{bin: script}
		if _, err := kc.Get("fob/test/slot"); !errors.Is(err, ErrKeychainUnavailable) {
			t.Errorf("lookup with %q returned %v, want unavailable", msg, err)
		}
	}
}

func TestHasDBusSessionFallback(t *testing.T) {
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
