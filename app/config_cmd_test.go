package app_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/app"
	"github.com/ayoisaiah/fob/internal/config"
)

func TestConfigCommandsAndFirstRun(t *testing.T) {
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

	if _, err := run("ls"); err != nil {
		t.Fatalf("fob ls failed: %v", err)
	}

	if err := os.Remove(cfgPath); err != nil {
		t.Fatalf("expected fob ls to create config.yaml: %v", err)
	}

	out, err := run("config", "path")
	if err != nil || strings.TrimSpace(out) != cfgPath {
		t.Fatalf("fob config path got (%q, %v), want %q", out, err, cfgPath)
	}

	if err := os.Remove(cfgPath); err != nil {
		t.Fatalf("expected config path to create config.yaml: %v", err)
	}

	out, err = run("config", "check")
	if err != nil || !strings.Contains(out, "Config valid:") {
		t.Fatalf("fob config check (missing file) got (%q, %v)", out, err)
	}

	if err := os.Remove(cfgPath); err != nil {
		t.Fatalf("expected config check to create config.yaml: %v", err)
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

func TestUnwritableConfig(t *testing.T) {
	if runtime.GOOS == testOSWindows || os.Geteuid() == 0 {
		t.Skip("requires Unix permissions enforced for the current user")
	}

	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("FOB_VAULT", "")
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	dir := filepath.Join(home, config.AppName)
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		args string
		fail bool
	}{
		{"ls --json", false},
		{"config path", false},
		{"config check", false},
		{"config init", true},
		{"config edit", true},
	} {
		var out, stderr bytes.Buffer

		cliApp := app.CreateCLIApp(strings.NewReader(""), &out, &stderr)

		err := cliApp.Run(t.Context(), append([]string{config.AppName}, strings.Fields(tc.args)...))
		if tc.fail {
			if !errors.Is(err, os.ErrPermission) {
				t.Fatalf("%v: expected permission error, got %v", tc.args, err)
			}

			continue
		}

		if err != nil || !strings.Contains(stderr.String(), "Using default settings") ||
			strings.Contains(
				stderr.String(),
				"Config valid",
			) || strings.Contains(out.String(), "warning:") {
			t.Fatalf("%v: err=%v stdout=%q stderr=%q", tc.args, err, out.String(), stderr.String())
		}
	}

	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, config.ConfigFilename), []byte("theme: dark\n"), 0); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Load(""); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected unreadable config to fail, got %v", err)
	}
}

func TestConfigPathAndEditWithBrokenConfig(t *testing.T) {
	xdgConfig := t.TempDir()
	xdgData := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgConfig)
	t.Setenv("XDG_DATA_HOME", xdgData)
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	cfgDir := filepath.Join(xdgConfig, config.AppName)
	cfgPath := filepath.Join(cfgDir, config.ConfigFilename)

	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) (string, error) {
		t.Helper()

		var out, errBuf bytes.Buffer

		cliApp := app.CreateCLIApp(strings.NewReader(""), &out, &errBuf)
		err := cliApp.Run(t.Context(), append([]string{config.AppName}, args...))

		return out.String() + errBuf.String(), err
	}

	for _, tc := range []struct {
		name    string
		content string
	}{
		{"invalid yaml", "theme: [unclosed\n"},
		{"invalid value", "default_vault: \"bad name!\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(cfgPath, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}

			out, err := run("config", "path")
			if err != nil || strings.TrimSpace(out) != cfgPath {
				t.Fatalf("fob config path got (%q, %v), want %q", out, err, cfgPath)
			}

			if runtime.GOOS == testOSWindows {
				return
			}

			editorPath := filepath.Join(t.TempDir(), "editor.sh")
			if err := os.WriteFile(
				editorPath,
				[]byte("#!/bin/sh\necho 'theme: dark' > \"$1\"\n"),
				0o700,
			); err != nil {
				t.Fatal(err)
			}

			t.Setenv("VISUAL", "")
			t.Setenv("EDITOR", editorPath)

			vaultDir := filepath.Join(xdgData, config.AppName)
			if err := os.MkdirAll(vaultDir, 0o700); err != nil {
				t.Fatal(err)
			}

			if err := os.Chmod(vaultDir, 0o755); err != nil {
				t.Fatal(err)
			}

			if _, err := run("config", "edit"); err == nil ||
				!strings.Contains(err.Error(), vaultDir) {
				t.Fatalf("expected vault directory error, got %v", err)
			}

			if data, err := os.ReadFile(cfgPath); err != nil || string(data) != tc.content {
				t.Fatalf("expected config to remain untouched, read error: %v", err)
			}

			if err := os.Chmod(vaultDir, 0o700); err != nil {
				t.Fatal(err)
			}

			if _, err := run("config", "edit"); err != nil {
				t.Fatalf("fob config edit failed to open and fix broken config: %v", err)
			}
		})
	}
}
