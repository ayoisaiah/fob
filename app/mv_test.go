//nolint:testpackage // Exercise unexported sameVaultFile and executeMove helpers.
package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/adrg/xdg"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

func TestSameVaultFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "vault.enc")

	if err := os.WriteFile(srcPath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	same, err := sameVaultFile("default", srcPath, "default", filepath.Join(dir, "other.enc"))
	if err != nil || !same {
		t.Fatalf("same name: got same=%v err=%v", same, err)
	}

	unclean := filepath.Join(dir, "sub", "..", "vault.enc")

	same, err = sameVaultFile("default", srcPath, "alias", unclean)
	if err != nil || !same {
		t.Fatalf("unclean path: got same=%v err=%v", same, err)
	}

	otherPath := filepath.Join(dir, "other.enc")

	same, err = sameVaultFile("default", srcPath, "work", otherPath)
	if err != nil || same {
		t.Fatalf("distinct nonexistent dst: got same=%v err=%v", same, err)
	}

	if runtime.GOOS == "windows" {
		return
	}

	linkPath := filepath.Join(dir, "link.enc")
	if err := os.Symlink(srcPath, linkPath); err != nil {
		t.Fatal(err)
	}

	same, err = sameVaultFile("default", srcPath, "alias", linkPath)
	if err != nil || !same {
		t.Fatalf("symlink: got same=%v err=%v", same, err)
	}
}

func TestExecuteMoveBatchAndPreflight(t *testing.T) {
	t.Parallel()

	const (
		moveSecretA = testCopySecret
		moveSecretB = "MFRGGZDFMZTWQ2LK"
		moveIssuer  = "service"
	)

	newVault := func(t *testing.T, name string) (string, *vault.Vault) {
		t.Helper()

		path := filepath.Join(t.TempDir(), name+".enc")

		v, err := vault.NewVault(path, "pass")
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(v.Lock)

		return path, v
	}

	t.Run("multi-item move prints in selection order after source removal", func(t *testing.T) {
		t.Parallel()

		srcPath, src := newVault(t, "src")
		dstPath, dst := newVault(t, "dst")

		first := account.Entry{Issuer: "zeta", Secret: moveSecretA}
		second := account.Entry{Issuer: "alpha", Secret: moveSecretB}

		for _, e := range []account.Entry{first, second} {
			if err := src.Add(e, false); err != nil {
				t.Fatal(err)
			}
		}

		var out bytes.Buffer
		if err := executeMove(
			&cli.Command{ErrWriter: &out},
			"src",
			"dst",
			src,
			dst,
			[]account.Entry{first, second},
		); err != nil {
			t.Fatalf("executeMove: %v", err)
		}

		got := out.String()
		if zIdx, aIdx := strings.Index(got, "zeta"), strings.Index(got, "alpha"); zIdx < 0 ||
			aIdx < 0 || zIdx > aIdx {
			t.Fatalf("expected output in selection order (zeta before alpha), got %q", got)
		}

		reSrc, err := vault.OpenExisting(srcPath, "pass")
		if err != nil {
			t.Fatal(err)
		}
		defer reSrc.Lock()

		reDst, err := vault.OpenExisting(dstPath, "pass")
		if err != nil {
			t.Fatal(err)
		}
		defer reDst.Lock()

		if len(reSrc.Items) != 0 || len(reDst.Items) != 2 {
			t.Fatalf("unexpected counts: src=%d dst=%d", len(reSrc.Items), len(reDst.Items))
		}
	})

	t.Run("stale source aborts before mutating destination", func(t *testing.T) {
		t.Parallel()

		srcPath, src := newVault(t, "src")
		dstPath, dst := newVault(t, "dst")

		target := account.Entry{Issuer: moveIssuer, Secret: moveSecretA}
		if err := src.Add(target, false); err != nil {
			t.Fatal(err)
		}

		other, err := vault.OpenExisting(srcPath, "pass")
		if err != nil {
			t.Fatal(err)
		}
		defer other.Lock()

		if err := other.Add(account.Entry{Issuer: "ext", Secret: moveSecretB}, false); err != nil {
			t.Fatal(err)
		}

		var out bytes.Buffer
		if err := executeMove(
			&cli.Command{ErrWriter: &out},
			"src",
			"dst",
			src,
			dst,
			[]account.Entry{target},
		); !errors.Is(err, vault.ErrVaultChanged) {
			t.Fatalf("expected ErrVaultChanged, got %v", err)
		}

		if out.Len() != 0 {
			t.Fatalf("expected no success output, got %q", out.String())
		}

		if len(dst.Items) != 0 {
			t.Fatalf("expected destination untouched in memory, got %d items", len(dst.Items))
		}

		if _, err := os.Stat(dstPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected destination file not created, got %v", err)
		}
	})

	t.Run(
		"source removal failure warns about both vaults and prints no success",
		func(t *testing.T) {
			t.Parallel()

			_, src := newVault(t, "src")
			dstPath, dst := newVault(t, "dst")

			existing := account.Entry{Issuer: moveIssuer, Secret: moveSecretA}
			if err := src.Add(existing, false); err != nil {
				t.Fatal(err)
			}

			missing := account.Entry{Issuer: "missing", Secret: moveSecretB}

			var out bytes.Buffer

			err := executeMove(
				&cli.Command{ErrWriter: &out},
				"src",
				"dst",
				src,
				dst,
				[]account.Entry{existing, missing},
			)
			if err == nil ||
				!strings.Contains(err.Error(), "saved 2 account(s) to vault 'dst'") ||
				!strings.Contains(err.Error(), "both vaults") {
				t.Fatalf("expected dual-vault warning error, got %v", err)
			}

			if out.Len() != 0 {
				t.Fatalf("expected no success lines on failure, got %q", out.String())
			}

			reDst, err := vault.OpenExisting(dstPath, "pass")
			if err != nil {
				t.Fatal(err)
			}
			defer reDst.Lock()

			if len(reDst.Items) != 2 {
				t.Fatalf(
					"expected destination save preserved with 2 items, got %d",
					len(reDst.Items),
				)
			}
		},
	)
}

func TestMoveToVaultDoesNotReusePasswordFlagsForDestination(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(xdg.Reload)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("FOB_PASS", "")
	xdg.Reload()

	srcCfg, err := config.Load("default")
	if err != nil {
		t.Fatal(err)
	}

	src, err := vault.NewVault(srcCfg.Paths.Vault, "src-pass")
	if err != nil {
		t.Fatal(err)
	}

	if err := src.Add(account.Entry{Issuer: iconGitHub, Account: workVaultName, Secret: testCopySecret}, false); err != nil {
		t.Fatal(err)
	}

	src.Lock()

	// --password-stdin unlocks source once; destination must NOT re-read empty stdin
	// or silently create a new vault with the source password.
	var out, errBuf bytes.Buffer

	app := CreateCLIApp(strings.NewReader("src-pass\n"), &out, &errBuf)

	err = app.Run(
		t.Context(),
		[]string{appName, "--password-stdin", "mv", "github:work", "--to-vault", workVaultName},
	)
	if err == nil {
		t.Fatal("expected mv --to-vault with --password-stdin to require destination password")
	}

	if strings.Contains(err.Error(), "password from stdin is empty") {
		t.Fatalf("destination re-read consumed stdin: %v", err)
	}

	if !errors.Is(err, ErrNoTTY) {
		t.Fatalf("expected ErrNoTTY for destination prompt, got %v", err)
	}

	dstCfg, err := config.Load("work")
	if err != nil {
		t.Fatal(err)
	}

	if vault.Exists(dstCfg.Paths.Vault) {
		t.Fatal("destination vault should not have been created with source password")
	}
}
