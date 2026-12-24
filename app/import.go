package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/backup"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vault"
)

var errImportCancelled = errors.New("import cancelled")

func newImportCmd() *cli.Command {
	return &cli.Command{
		Name:      "import",
		Category:  categoryBackups,
		Usage:     "Import authenticators from a backup file or QR image",
		ArgsUsage: "FILE... | -",
		Description: "Examples:\n" +
			"  fob import backup.fob\n" +
			"  fob import --compare --json backup.json\n" +
			"  fob import qr1.png qr2.jpg",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "format",
				Aliases: []string{"F"},
				Value:   backup.FormatAuto,
				Usage:   fmt.Sprintf("Backup format (%s)", backup.FormatList(true)),
			},
			&cli.BoolFlag{
				Name:  "strict",
				Usage: "Fail and import nothing if any entry would be left out or renamed",
			},
			&cli.BoolFlag{
				Name:  "dry-run",
				Usage: "Validate the backup without modifying your vault",
			},
			&cli.BoolFlag{
				Name:  "compare",
				Usage: "Compare entries against the vault without modifying it (implies --dry-run)",
			},
			&cli.BoolFlag{
				Name:    "interactive",
				Aliases: []string{"i"},
				Usage:   "Interactively select accounts to import",
			},
			newJSONFlag(),
		},
		Action: importAction,
	}
}

const maxImportBytes = 32 << 20 // 32 MiB

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > limit {
		clear(data)
		return nil, fmt.Errorf("input exceeds maximum size of %d bytes", limit)
	}

	return data, nil
}

func readBoundedFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	return readBounded(f, limit)
}

func readImportData(cmd *cli.Command) ([]byte, error) {
	args := cmd.Args().Slice()
	if len(args) == 0 {
		return nil, apperr.WithExitCode(
			exitUsage,
			errors.New("expected one or more backup files or - for stdin"),
		)
	}

	if len(args) == 1 {
		var (
			data []byte
			err  error
		)

		if args[0] == "-" {
			if cmd.Bool("password-stdin") {
				return nil, apperr.WithExitCode(
					exitUsage,
					errors.New(
						"--password-stdin cannot be used when reading import data from stdin (-)",
					),
				)
			}

			data, err = readBounded(cmd.Root().Reader, maxImportBytes)
		} else {
			data, err = readBoundedFile(args[0], maxImportBytes)
		}

		if err != nil {
			return nil, err
		}

		if otpauth.IsImageData(data) {
			defer clear(data)

			text, err := otpauth.DecodeQRText(data)
			if err != nil {
				return nil, err
			}

			return []byte(text + "\n"), nil
		}

		return data, nil
	}

	lines := make([]string, 0, len(args))
	for _, path := range args {
		if path == "-" {
			return nil, errors.New("stdin (-) cannot be combined with multiple files")
		}

		data, err := readBoundedFile(path, maxImportBytes)
		if err != nil {
			return nil, err
		}

		if !otpauth.IsImageData(data) {
			clear(data)
			return nil, fmt.Errorf("multiple files are only supported for QR code images: %s", path)
		}

		text, err := otpauth.DecodeQRText(data)
		clear(data)

		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}

		lines = append(lines, text)
	}

	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func importAction(_ context.Context, cmd *cli.Command) error {
	compare := cmd.Bool("compare")
	dryRun := cmd.Bool("dry-run") || compare
	jsonOut := cmd.Bool("json")

	if jsonOut && !dryRun {
		return apperr.WithExitCode(
			exitUsage,
			errors.New("--json is only supported with --dry-run or --compare"),
		)
	}

	format, err := backup.Lookup(cmd.String("format"), true)
	if err != nil {
		return err
	}

	data, err := readImportData(cmd)
	if err != nil {
		return err
	}
	// Best-effort clear of the raw backup/URI buffer; Go strings and parser copies may persist.
	defer clear(data)

	password := func() (string, error) { return getBackupPassword(false) }

	entries, parseSkipped, err := backup.Parse(data, format.Name, password)
	if err != nil {
		if args := cmd.Args().Slice(); len(args) == 1 && args[0] != "-" {
			return fmt.Errorf("%w: %s", err, args[0])
		}

		return err
	}

	leftOut := make([]vault.SkippedEntry, len(parseSkipped))
	for i, s := range parseSkipped {
		leftOut[i] = vault.SkippedEntry{Name: s.Name, Reason: s.Reason}
	}

	strict := cmd.Bool("strict")

	if cmd.Bool("interactive") {
		var cancelled bool

		entries, cancelled, err = selectEntries(
			entries,
			"Select accounts to import",
			"import",
			true,
		)
		if err != nil {
			return err
		}

		if cancelled {
			return apperr.WithExitCode(exitCancelled, errImportCancelled)
		}

		if len(entries) == 0 {
			fmt.Fprintln(cmd.ErrWriter, "No accounts selected; nothing imported.")
			return nil
		}
	}

	if dryRun {
		return runImportDryRun(cmd, entries, leftOut, compare, jsonOut, strict)
	}

	if strict && len(leftOut) > 0 {
		printImportSummary(cmd.ErrWriter, "Imported", 0, 0, nil, leftOut)
		return vault.ErrImportStrict
	}

	return withVault(cmd, true, func(_ *config.Config, v *vault.Vault) error {
		res, err := v.Import(entries, strict)
		leftOut = append(leftOut, res.Skipped...)

		if err != nil {
			if errors.Is(err, vault.ErrImportStrict) {
				printImportSummary(
					cmd.ErrWriter,
					"Imported",
					0,
					res.Duplicates,
					res.Renamed,
					leftOut,
				)
			}

			return err
		}

		printImportSummary(
			cmd.ErrWriter,
			"Imported",
			res.Imported,
			res.Duplicates,
			res.Renamed,
			leftOut,
		)

		return nil
	})
}

func runImportDryRun(
	cmd *cli.Command,
	entries []account.Entry,
	leftOut []vault.SkippedEntry,
	compare, jsonOut, strict bool,
) error {
	if compare {
		return withVault(cmd, false, func(_ *config.Config, v *vault.Vault) error {
			diff, err := v.CompareImport(entries)
			if err != nil {
				return err
			}

			leftOut = append(leftOut, diff.Skipped...)

			if jsonOut {
				if err := printImportDiffJSON(cmd.Writer, &diff, leftOut); err != nil {
					return err
				}
			} else {
				printImportDiff(cmd.ErrWriter, &diff, leftOut)
			}

			if strict && (len(diff.Renamed) > 0 || len(leftOut) > 0) {
				return vault.ErrImportStrict
			}

			return nil
		})
	}

	res, err := vault.PreviewImport(entries)
	if err != nil {
		return err
	}

	leftOut = append(leftOut, res.Skipped...)

	if jsonOut {
		if err := writeJSON(cmd.Writer, importDryRunJSON{
			Validated:  res.Imported,
			Duplicates: res.Duplicates,
			Renamed:    res.Renamed,
			LeftOut:    leftOut,
		}); err != nil {
			return err
		}
	} else {
		printImportSummary(
			cmd.ErrWriter,
			"Validated",
			res.Imported,
			res.Duplicates,
			res.Renamed,
			leftOut,
		)
	}

	if strict && (len(res.Renamed) > 0 || len(leftOut) > 0) {
		return vault.ErrImportStrict
	}

	return nil
}
