package app

import (
	"errors"
	"fmt"
	"os"

	"charm.land/huh/v2"
	"golang.org/x/term"
)

// ErrNoTTY indicates a password prompt was required without a controlling terminal.

// getMasterPassword retrieves the vault password from FOB_PASS or an
// interactive prompt. When creating is true, the user is asked to confirm
// the password. When promptOnly is true, FOB_PASS is ignored.
func getMasterPassword(creating, promptOnly bool) (string, error) {
	hint := "--password-file or --password-stdin"

	if !promptOnly {
		if envPass := os.Getenv("FOB_PASS"); envPass != "" {
			return envPass, nil
		}

		hint = "--password-file, --password-stdin, or FOB_PASS"
	}

	title := "🔒 Enter vault password"
	if creating {
		title = "🔒 Create vault password"
	}

	return promptPassword(
		title,
		"🔒 Confirm vault password",
		hint,
		"vault password",
		creating,
	)
}

// getNewMasterPassword retrieves a new vault password from FOB_NEW_PASS or an
// interactive confirmation prompt.
func getNewMasterPassword() (string, error) {
	if envPass := os.Getenv("FOB_NEW_PASS"); envPass != "" {
		return envPass, nil
	}

	return promptPassword(
		"🔒 Enter new vault password",
		"🔒 Confirm new vault password",
		"FOB_NEW_PASS",
		"vault password",
		true,
	)
}

// getBackupPassword retrieves a backup password from FOB_BACKUP_PASS or an
// interactive prompt. When creating is true, the user is asked to confirm
// the password.
func getBackupPassword(creating bool) (string, error) {
	if envPass := os.Getenv("FOB_BACKUP_PASS"); envPass != "" {
		return envPass, nil
	}

	title := "🔒 Enter backup password"
	if creating {
		title = "🔒 Create backup password"
	}

	return promptPassword(
		title,
		"🔒 Confirm backup password",
		"FOB_BACKUP_PASS",
		"backup password",
		creating,
	)
}

func promptPassword(title, confirmTitle, hint, subject string, confirm bool) (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", ErrNoTTY.Wrap(
			fmt.Errorf(
				"cannot prompt for a %s without a controlling terminal. Run interactively or use %s",
				subject,
				hint,
			),
		)
	}

	var password string

	fields := []huh.Field{
		huh.NewInput().
			Title(title).
			Prompt("Password: ").
			Value(&password).
			EchoMode(huh.EchoModePassword).
			Validate(func(str string) error {
				if str == "" {
					return errors.New("password cannot be empty")
				}

				return nil
			}),
	}

	var confirmPass string
	if confirm {
		fields = append(fields, huh.NewInput().
			Title(confirmTitle).
			Prompt("Confirm: ").
			Value(&confirmPass).
			EchoMode(huh.EchoModePassword).
			Validate(func(str string) error {
				if str != password {
					return errors.New("passwords do not match")
				}

				return nil
			}),
		)
	}

	form := huh.NewForm(huh.NewGroup(fields...))
	if err := form.Run(); err != nil {
		if pathErr, ok := errors.AsType[*os.PathError](err); ok && pathErr.Path == "/dev/tty" {
			return "", ErrNoTTY.Wrap(
				fmt.Errorf(
					"cannot prompt for a %s without a controlling terminal. Run interactively or use %s",
					subject,
					hint,
				),
			)
		}

		return "", fmt.Errorf("failed to read password: %w", err)
	}

	return password, nil
}
