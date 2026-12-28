package config_test

import (
	"errors"
	"syscall"
	"testing"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/internal/config"
)

func TestLoadRemovesPartialConfig(t *testing.T) {
	home := t.TempDir()
	t.Cleanup(xdg.Reload)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	xdg.Reload()

	// Allow one byte through before the write fails.
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}

	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 1, Max: limit.Max}); err != nil {
		t.Fatal(err)
	}

	_, loadErr := config.Load("")

	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}

	if !errors.Is(loadErr, syscall.EFBIG) {
		t.Fatalf("expected file size limit error, got %v", loadErr)
	}

	cfg, err := config.Load("")
	if err != nil || !cfg.Created {
		t.Fatalf("expected retry to create config.yaml, got %v", err)
	}
}
