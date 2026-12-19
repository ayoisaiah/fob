//go:build linux || freebsd || openbsd || netbsd

//nolint:testpackage // Exercise unexported CLI clipboard hooks.
package app

import (
	"context"
	"errors"
	"slices"
	"testing"
)

const (
	testFailHelper = "fail"
	testXSelHelper = "xsel"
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

	if got := x11WriteCmds(); len(got) != 2 || got[0].name != "xclip" ||
		got[1].name != testXSelHelper {
		t.Fatalf("unexpected x11 write cmds: %v", got)
	}

	if got := x11ReadCmds(); len(got) != 2 || got[0].name != "xclip" ||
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
