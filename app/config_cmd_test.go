package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/app"
	"github.com/ayoisaiah/fob/internal/config"
)

func TestConfigCommandsAndReadOnlyCommands(t *testing.T) {
	xdgConfig := t.TempDir()
	xdgData := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgConfig)
	t.Setenv("XDG_DATA_HOME", xdgData)
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	cfgPath := filepath.Join(xdgConfig, config.AppName, config.ConfigFilename)

	run := func(args ...string) (string, error) {
		t.Helper()

		var out, errBuf bytes.Buffer

		cliApp := app.CreateCLIApp(strings.NewReader(""), &out, &errBuf)
		err := cliApp.Run(t.Context(), append([]string{config.AppName}, args...))

		return out.String() + errBuf.String(), err
	}

	// Read-only commands like ls must not create config.yaml.
	if _, err := run("ls"); err != nil {
		t.Fatalf("fob ls failed: %v", err)
	}

	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("fob ls should not create config.yaml, err=%v", err)
	}

	// config path prints the expected path without creating the file.
	out, err := run("config", "path")
	if err != nil || strings.TrimSpace(out) != cfgPath {
		t.Fatalf("fob config path got (%q, %v), want %q", out, err, cfgPath)
	}

	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("fob config path should not create config.yaml, err=%v", err)
	}

	// config check reports defaults when config.yaml does not exist yet.
	out, err = run("config", "check")
	if err != nil || !strings.Contains(out, "using defaults") {
		t.Fatalf("fob config check (missing file) got (%q, %v)", out, err)
	}

	// config init creates config.yaml once and reports existing file on repeat.
	out, err = run("config", "init")
	if err != nil || !strings.Contains(out, "Created config file:") {
		t.Fatalf("fob config init got (%q, %v)", out, err)
	}

	out, err = run("config", "check")
	if err != nil || !strings.Contains(out, "Config valid:") {
		t.Fatalf("fob config check (valid file) got (%q, %v)", out, err)
	}

	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected config.yaml created by config init: %v", err)
	}

	out, err = run("config", "init")
	if err != nil || !strings.Contains(out, "already exists") {
		t.Fatalf("second fob config init got (%q, %v)", out, err)
	}

	// config edit reports a clear error when no editor is set.
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")

	if _, err := run("config", "edit"); err == nil || !strings.Contains(err.Error(), "EDITOR") {
		t.Fatalf("expected missing editor error, got %v", err)
	}

	if runtime.GOOS != testOSWindows {
		// Fake editor writes a valid edit and succeeds.
		editorPath := filepath.Join(t.TempDir(), "editor.sh")
		if err := os.WriteFile(
			editorPath,
			[]byte("#!/bin/sh\necho 'icons: false' > \"$1\"\n"),
			0o700,
		); err != nil {
			t.Fatal(err)
		}

		t.Setenv("EDITOR", editorPath)

		if _, err := run("config", "edit"); err != nil {
			t.Fatalf("fob config edit failed with valid editor output: %v", err)
		}

		// Fake editor writes an invalid config and validation fails.
		if err := os.WriteFile(
			editorPath,
			[]byte("#!/bin/sh\necho 'default_vault: \"bad name!\"' > \"$1\"\n"),
			0o700,
		); err != nil {
			t.Fatal(err)
		}

		if _, err := run("config", "edit"); err == nil ||
			!strings.Contains(err.Error(), "invalid config after edit") {
			t.Fatalf("expected post-edit validation error, got %v", err)
		}

		if _, err := run("config", "check"); err == nil {
			t.Fatal("expected fob config check to fail on invalid config")
		}
	}
}
