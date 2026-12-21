//go:build linux || freebsd || openbsd || netbsd

//nolint:testpackage // Exercise unexported CLI clipboard hooks.
package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/ayoisaiah/fob/internal/vault"
)

const (
	testFailHelper  = "fail"
	testXClipHelper = "xclip"
	testXSelHelper  = "xsel"
)

func TestWaylandAndX11Cmds(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")

	if cmds := waylandWriteCmds("123456"); cmds != nil {
		t.Fatalf("expected nil wayland write cmds without WAYLAND_DISPLAY, got %v", cmds)
	}

	if cmds := waylandReadCmds(); cmds != nil {
		t.Fatalf("expected nil wayland read cmds without WAYLAND_DISPLAY, got %v", cmds)
	}

	if cmds := x11WriteCmds(); cmds != nil {
		t.Fatalf("expected nil x11 write cmds without DISPLAY, got %v", cmds)
	}

	if cmds := x11ReadCmds(); cmds != nil {
		t.Fatalf("expected nil x11 read cmds without DISPLAY, got %v", cmds)
	}

	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", ":0")

	if got := waylandWriteCmds("123456"); len(got) != 1 || got[0].name != "wl-copy" ||
		len(got[0].args) != 0 {
		t.Fatalf("unexpected wayland write cmds: %v", got)
	}

	if got := waylandWriteCmds(""); len(got) != 1 || got[0].name != "wl-copy" ||
		!slices.Equal(got[0].args, []string{"--clear"}) {
		t.Fatalf("unexpected wayland clear cmds: %v", got)
	}

	if got := waylandReadCmds(); len(got) != 1 || got[0].name != "wl-paste" ||
		!slices.Equal(got[0].args, []string{"--no-newline"}) {
		t.Fatalf("unexpected wayland read cmds: %v", got)
	}

	if got := x11WriteCmds(); len(got) != 2 || got[0].name != testXClipHelper ||
		got[1].name != testXSelHelper {
		t.Fatalf("unexpected x11 write cmds: %v", got)
	}

	if got := x11ReadCmds(); len(got) != 2 || got[0].name != testXClipHelper ||
		got[1].name != testXSelHelper {
		t.Fatalf("unexpected x11 read cmds: %v", got)
	}
}

func TestTryCLIWriteFallback(t *testing.T) {
	origLook, origRun := clipLookPath, clipRunWrite
	defer func() {
		clipLookPath, clipRunWrite = origLook, origRun
	}()

	var calls []string

	clipLookPath = func(name string) (string, error) {
		if name == testMissing {
			return "", errors.New("not found")
		}

		return "/usr/bin/" + name, nil
	}

	clipRunWrite = func(_ context.Context, name string, _ []string, input string) error {
		calls = append(calls, name+":"+input)
		if name == testFailHelper {
			return errors.New("exit 1")
		}

		return nil
	}

	ok := tryCLIWrite([]clipCmd{
		{name: testMissing},
		{name: testFailHelper},
		{name: testXSelHelper},
		{name: "unused"},
	}, "123456")
	if !ok || !slices.Equal(calls, []string{"fail:123456", "xsel:123456"}) {
		t.Fatalf("ok=%v calls=%v", ok, calls)
	}

	calls = nil

	if tryCLIWrite([]clipCmd{{name: testMissing}, {name: testFailHelper}}, "123456") {
		t.Fatal("expected false when all helpers fail")
	}
}

func TestTryCLIReadFallback(t *testing.T) {
	origLook, origRun := clipLookPath, clipRunRead
	defer func() {
		clipLookPath, clipRunRead = origLook, origRun
	}()

	clipLookPath = func(name string) (string, error) {
		if name == testMissing {
			return "", errors.New("not found")
		}

		return "/usr/bin/" + name, nil
	}

	clipRunRead = func(_ context.Context, name string, _ []string) ([]byte, error) {
		if name == testFailHelper {
			return nil, errors.New("exit 1")
		}

		return []byte("123456"), nil
	}

	got, ok := tryCLIRead([]clipCmd{
		{name: testMissing},
		{name: testFailHelper},
		{name: "wl-paste"},
	})
	if !ok || got != "123456" {
		t.Fatalf("got=%q ok=%v", got, ok)
	}

	if _, ok := tryCLIRead([]clipCmd{{name: testMissing}, {name: testFailHelper}}); ok {
		t.Fatal("expected false when all helpers fail")
	}
}

func TestEnvWithoutSecrets(t *testing.T) {
	t.Parallel()

	env := []string{
		"PATH=/usr/bin",
		"FOB_PASS=secret",
		"FOB_NEW_PASS=new-secret",
		"FOB_BACKUP_PASS=backup-secret",
		"DISPLAY=:0",
		"FOB_PASS_OTHER=keep",
	}
	want := []string{"PATH=/usr/bin", "DISPLAY=:0", "FOB_PASS_OTHER=keep"}

	if got := vault.EnvWithoutSecrets(env); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestWritePlatformClipboardPrefersX11CLI(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", ":0")

	origLook, origRun := clipLookPath, clipRunWrite
	defer func() {
		clipLookPath, clipRunWrite = origLook, origRun
	}()

	var called string

	clipLookPath = func(name string) (string, error) {
		if name == testXClipHelper {
			return "/usr/bin/xclip", nil
		}

		return "", errors.New("not found")
	}

	clipRunWrite = func(_ context.Context, name string, _ []string, input string) error {
		called = name + ":" + input
		return nil
	}

	if err := writePlatformClipboard("123456"); err != nil {
		t.Fatalf("writePlatformClipboard failed: %v", err)
	}

	if called != "xclip:123456" {
		t.Fatalf("expected xclip to run before clipboard library, got %q", called)
	}
}
