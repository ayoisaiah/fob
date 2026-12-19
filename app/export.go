package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"charm.land/huh/v2"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
)

var exportCmd = cli.Command{
	Name:  "export",
	Usage: localize.T("cmd.export.usage"),
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    "format",
			Aliases: []string{"f"},
			Value:   string(config.FormatFob),
			Usage:   "Export format (otpauth, stratum, aegis, 2fas, google, bitwarden, fob)",
		},
		&cli.StringFlag{
			Name:    "output",
			Aliases: []string{"o"},
			Usage:   "Write export to a file instead of stdout",
		},
		&cli.BoolFlag{
			Name:    "yes",
			Aliases: []string{"y"},
			Usage:   "Skip plaintext confirmation (still prompt before overwriting)",
		},
		&cli.BoolFlag{
			Name:  "unencrypted",
			Usage: "Export unencrypted plaintext secrets (opts out of encryption for fob and aegis)",
		},
		&cli.BoolFlag{
			Name:  flagForceName,
			Usage: "Export and overwrite existing files without confirmation",
		},
	},
	Action: exportAction,
}

func exportAction(_ context.Context, cmd *cli.Command) error {
	format, err := config.ParseBackupFormat(cmd.String("format"), false)
	if err != nil {
		return err
	}

	encrypt := format.SupportsEncryption() && !cmd.Bool("unencrypted")

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault.Fmt(enrollmentCommand(cfg.VaultName))
	}

	outPath := cmd.String("output")

	toFile := outPath != "" && outPath != "-"
	if toFile {
		reserved, err := cfg.IsVaultPath(outPath)
		if err != nil {
			return fmt.Errorf("check export destination: %w", err)
		}

		if reserved {
			return errors.New("refusing to export to a vault file")
		}
	} else if format == config.FormatFob && encrypt {
		if f, ok := cmd.Writer.(*os.File); ok && isTerminal(f) {
			return errors.New(
				"refusing to write binary encrypted fob export to a terminal; pass --output <file> or redirect stdout",
			)
		}
	}

	v, err := openVault(cmd, cfg.Paths.Vault)
	if err != nil {
		return err
	}

	items := v.List()
	if len(items) == 0 {
		return errors.New("vault contains no accounts to export")
	}

	entries := make([]config.NewOpts, len(items))
	for i := range items {
		entries[i] = config.NewOpts{
			Issuer:    items[i].Issuer,
			Account:   items[i].Account,
			Type:      items[i].Type,
			Secret:    items[i].Secret,
			Algorithm: items[i].Algorithm,
			Digits:    items[i].Digits,
			Period:    items[i].Period,
			Pinned:    items[i].Pinned,
			CreatedAt: items[i].CreatedAt,
		}
	}

	data, err := serializeExport(entries, format, encrypt)
	if err != nil {
		return err
	}

	force := cmd.Bool("force")

	overwrite := force
	if toFile && !force {
		_, err := os.Lstat(outPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}

		overwrite = err == nil
	}

	if !force && (overwrite || (!encrypt && !cmd.Bool("yes"))) {
		confirmed, err := confirmExport(cmd, outPath, len(entries), format, overwrite, encrypt)
		if err != nil {
			return err
		}

		if !confirmed {
			return nil
		}
	}

	if toFile {
		if err := writeExport(outPath, data, overwrite); err != nil {
			return err
		}

		fmt.Fprintf(
			cmd.Writer,
			"Exported %d TOTP accounts to %s (%s).\n",
			len(entries),
			outPath,
			format,
		)

		return nil
	}

	_, err = cmd.Writer.Write(data)

	return err
}

func writeExport(path string, data []byte, overwrite bool) error {
	tmp, err := createExportTemp(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}

	if overwrite {
		return os.Rename(tmp.Name(), path)
	}

	// A file created after the prompt must not be overwritten.
	return os.Link(tmp.Name(), path)
}

func serializeExport(
	entries []config.NewOpts,
	format config.BackupFormat,
	encrypt bool,
) ([]byte, error) {
	if !encrypt {
		return config.FormatBackup(entries, format)
	}

	backupPass, err := vault.GetBackupPassword(true)
	if err != nil {
		return nil, err
	}

	if format == config.FormatFob {
		return vault.MarshalEncryptedBackup(entries, backupPass)
	}

	if format == config.FormatAegis {
		return config.FormatEncryptedAegisBackup(entries, backupPass)
	}

	return nil, fmt.Errorf("encryption is not supported for %s format", format)
}

func confirmExport(
	cmd *cli.Command,
	outPath string,
	count int,
	format config.BackupFormat,
	overwrite, encrypt bool,
) (bool, error) {
	title := fmt.Sprintf("Export %d unencrypted TOTP secrets as %s?", count, format)
	desc := yellow.Render("⚠ Anyone with this output can generate your 2FA codes.")

	if overwrite {
		if !isTerminal(os.Stdin) {
			return false, fmt.Errorf(
				"refusing to overwrite %q without confirmation (use --force)",
				outPath,
			)
		}

		if encrypt {
			title = fmt.Sprintf(
				"Overwrite %q with %d encrypted TOTP secrets (%s)?",
				outPath,
				count,
				format,
			)
			desc = ""
		} else {
			title = fmt.Sprintf("Overwrite %q with %d unencrypted TOTP secrets (%s)?", outPath, count, format)
		}
	} else if !isTerminal(os.Stdin) {
		return false, errors.New(
			"refusing to export plaintext secrets without confirmation in non-interactive mode (use --yes)",
		)
	}

	km := huh.NewDefaultKeyMap()
	km.Quit.SetKeys(keyCtrlC, keyEsc)
	km.Quit.SetHelp(keyEsc, "cancel")

	confirmed := false
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title(title).
				Description(desc).
				Affirmative("Export").
				Negative("Cancel").
				Value(&confirmed),
		),
	).WithKeyMap(km).WithOutput(cmd.ErrWriter)

	if err := form.Run(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return false, nil
		}

		return false, err
	}

	return confirmed, nil
}
