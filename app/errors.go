package app

import (
	"errors"

	"github.com/ayoisaiah/fob/internal/apperr"
)

var (
	// Action / lookup / CLI errors.
	ErrNoTTY       = &apperr.Error{Message: "no controlling terminal"}
	errNoTTYPrompt = &apperr.Error{
		Message: "cannot prompt for a %s without a controlling terminal. Run interactively or use %s",
	}
	errEmptyPassword     = &apperr.Error{Message: "password cannot be empty"}
	errPasswordsMismatch = &apperr.Error{Message: "passwords do not match"}
	errReadPassword      = &apperr.Error{Message: "failed to read password"}
	errNeedPassword      = &apperr.Error{Message: "password required"}

	errJSONWithRaw = &apperr.Error{
		Message:  "--json and --raw cannot be used together",
		ExitCode: exitUsage,
	}
	errClipboardWrite     = &apperr.Error{Message: "clipboard unavailable"}
	errInvalidMinValidity = &apperr.Error{
		Message:  "min-validity must be a non-negative duration",
		ExitCode: exitUsage,
	}
	errNoVaultTpl = &apperr.Error{
		Message:  "vault does not exist yet. Run '%s' to add an authenticator",
		ExitCode: exitNoVault,
	}
	errServiceNotFoundTpl = &apperr.Error{
		Message:  "no matching authenticator found for '%s'",
		ExitCode: exitNoMatch,
	}
	errAmbiguousMatchTpl = &apperr.Error{
		Message:  "ambiguous match for '%s': %s (specify issuer:account)",
		ExitCode: exitAmbiguous,
	}
	errCodeUsage = &apperr.Error{
		Message:  "expected exactly one account query (e.g. 'fob code github')",
		ExitCode: exitUsage,
	}
	errUnknownRootCmd = &apperr.Error{
		Message:  "unknown command %q (use 'fob code %s' to look up a code)",
		ExitCode: exitUsage,
	}
	errUnknownSubCmd = &apperr.Error{
		Message:  "unknown command %q for %q",
		ExitCode: exitUsage,
	}
	errClipboardHOTPRestore = &apperr.Error{
		Message: "clipboard unavailable and HOTP counter could not be restored",
	}
	errNoSharedWindow = &apperr.Error{
		Message: "no shared code window meets min-validity within one rotation",
	}
	errMinValidityExceeds = &apperr.Error{
		Message:  "min-validity (%s) exceeds account period (%ds)",
		ExitCode: exitUsage,
	}

	// Clipboard clearer errors.
	errReadExpectedClipboard = &apperr.Error{Message: "read expected clipboard value"}
	errLocateExecutable      = &apperr.Error{Message: "locate executable for clipboard clear"}
	errOpenClipboardPipe     = &apperr.Error{Message: "open stdin pipe for clipboard clear"}
	errStartClipboardClearer = &apperr.Error{Message: "start clipboard clearer"}
	errSendClipboardClearer  = &apperr.Error{Message: "send code to clipboard clearer"}

	// Config command errors.
	errNoEditor         = &apperr.Error{Message: "no editor configured; set VISUAL or EDITOR"}
	errNoEditorWithPath = &apperr.Error{Message: "config path: %s"}
	errConfigCmdArgs    = &apperr.Error{
		Message:  "config %s takes no arguments",
		ExitCode: exitUsage,
	}
	errRunEditor       = &apperr.Error{Message: "run editor"}
	errInvalidCfgAfter = &apperr.Error{Message: "invalid config after edit"}

	// Edit command errors.
	errEditUsage = &apperr.Error{
		Message:  "specify one authenticator and at least one OTP setting",
		ExitCode: exitUsage,
	}
	errEditNonInteractive = &apperr.Error{
		Message:  "non-interactive edits require --yes",
		ExitCode: exitUsage,
	}
	errEditCancelled = &apperr.Error{
		Message:  "edit cancelled",
		ExitCode: exitCancelled,
	}
	errInvalidHOTPCounter = &apperr.Error{
		Message:  "invalid HOTP counter",
		ExitCode: exitUsage,
	}

	// Export command errors.
	errExportCancelled = &apperr.Error{
		Message:  "export cancelled",
		ExitCode: exitCancelled,
	}
	errCheckExportDest   = &apperr.Error{Message: "check export destination"}
	errExportToVaultFile = &apperr.Error{Message: "refusing to export to a vault file"}
	errVaultEmptyExport  = &apperr.Error{Message: "vault contains no accounts to export"}
	errExportDestIsDir   = &apperr.Error{Message: "export destination %q is a directory"}
	errBinaryExportTTY   = &apperr.Error{
		Message:  "refusing to write binary encrypted %s export to a terminal; pass --output <file> or redirect stdout",
		ExitCode: exitUsage,
	}
	errPlaintextExportTTY = &apperr.Error{
		Message:  "refusing to write plaintext secrets to a terminal; pass --output <file>, redirect stdout, or use --allow-tty",
		ExitCode: exitUsage,
	}
	errExportNonInteractive = &apperr.Error{
		Message:  "refusing to export plaintext secrets without confirmation in non-interactive mode (use --yes)",
		ExitCode: exitUsage,
	}
	errOverwritePlaintext = &apperr.Error{
		Message:  "refusing to overwrite %q with unencrypted secrets without confirmation (use --yes --force)",
		ExitCode: exitUsage,
	}
	errOverwriteConfirm = &apperr.Error{
		Message:  "refusing to overwrite %q without confirmation (use --force)",
		ExitCode: exitUsage,
	}

	// Import command errors.
	errImportCancelled = &apperr.Error{
		Message:  "import cancelled",
		ExitCode: exitCancelled,
	}
	errInteractiveSelectTTY = &apperr.Error{
		Message:  "interactive selection requires a terminal",
		ExitCode: exitUsage,
	}
	errInputTooLarge = &apperr.Error{Message: "input exceeds maximum size of %d bytes"}
	errImportUsage   = &apperr.Error{
		Message:  "expected one or more backup files or - for stdin",
		ExitCode: exitUsage,
	}
	errImportPassStdinConflict = &apperr.Error{
		Message:  "--password-stdin cannot be used when reading import data from stdin (-)",
		ExitCode: exitUsage,
	}
	errImportStdinMulti = &apperr.Error{
		Message:  "stdin (-) cannot be combined with multiple files",
		ExitCode: exitUsage,
	}
	errImportMultiNonQR = &apperr.Error{
		Message:  "multiple files are only supported for QR code images: %s",
		ExitCode: exitUsage,
	}
	errImportPathPrefix = &apperr.Error{Message: "%s"}
	errImportJSONFlag   = &apperr.Error{
		Message:  "--json is only supported with --dry-run or --compare",
		ExitCode: exitUsage,
	}

	// Keychain / list / passwd command errors.
	errKeychainCmdArgs = &apperr.Error{
		Message:  "keychain %s takes no arguments (use --vault <name> to select a vault)",
		ExitCode: exitUsage,
	}
	errListArgs = &apperr.Error{
		Message:  "ls takes no arguments",
		ExitCode: exitUsage,
	}
	errVaultListArgs = &apperr.Error{
		Message:  "vault ls takes no arguments",
		ExitCode: exitUsage,
	}
	errPasswdArgs = &apperr.Error{
		Message:  "passwd takes no arguments (use --vault <name> to select a vault)",
		ExitCode: exitUsage,
	}

	// Move / rename command errors.
	errRenameUsage = &apperr.Error{
		Message:  "specify the current and new authenticator names (e.g. 'fob mv github:work github:personal')",
		ExitCode: exitUsage,
	}
	errMoveVaultUsage = &apperr.Error{
		Message:  "specify an authenticator to move (e.g. 'fob mv github:work --to-vault work')",
		ExitCode: exitUsage,
	}
	errSameVault = &apperr.Error{
		Message:  "source and destination vaults are the same",
		ExitCode: exitUsage,
	}
	errEmptyIssuer = &apperr.Error{
		Message:  "issuer cannot be empty",
		ExitCode: exitUsage,
	}
	errMoveCancelled = &apperr.Error{
		Message:  "move cancelled",
		ExitCode: exitCancelled,
	}
	errVaultEmptyMove = &apperr.Error{Message: "vault contains no accounts to move"}
	errStatSrcVault   = &apperr.Error{Message: "stat source vault"}
	errStatDstVault   = &apperr.Error{Message: "stat destination vault"}
	errMovePartial    = &apperr.Error{
		Message: "saved %d account(s) to vault '%s', but failed to remove from '%s'; " +
			"moved secrets now exist in both vaults until removed from '%s'",
	}

	// New command errors.
	errEnrollmentCancelled = &apperr.Error{
		Message:  "enrollment cancelled",
		ExitCode: exitCancelled,
	}
	errNewTooManyArgs = &apperr.Error{
		Message:  "expected at most one argument (<issuer>[:<account>]); pass secrets via stdin instead (e.g. 'echo <secret> | fob new github:work')",
		ExitCode: exitUsage,
	}
	errNewNonInteractive = &apperr.Error{
		Message:  "issuer and secret are required in non-interactive mode (e.g. 'echo <secret> | fob new github:work')",
		ExitCode: exitUsage,
	}
	errSaveImportNonInteractive = &apperr.Error{
		Message:  "refusing to save imported authenticator without confirmation in non-interactive mode (use --yes)",
		ExitCode: exitUsage,
	}
	errNewPassStdin = &apperr.Error{
		Message:  "--password-stdin cannot be used when reading the secret from stdin",
		ExitCode: exitUsage,
	}
	errReadSecretStdin  = &apperr.Error{Message: "read secret from stdin"}
	errCounterNeedsHOTP = &apperr.Error{
		Message:  "--counter requires HOTP",
		ExitCode: exitUsage,
	}
	errPINNeedsYandex = &apperr.Error{
		Message:  "--pin requires Yandex",
		ExitCode: exitUsage,
	}
	errDigitsPositive = &apperr.Error{
		Message:  "digits must be positive",
		ExitCode: exitUsage,
	}
	errHOTPNoPeriod = &apperr.Error{
		Message:  "HOTP has no period",
		ExitCode: exitUsage,
	}
	errPeriodPositive = &apperr.Error{
		Message:  "period must be positive",
		ExitCode: exitUsage,
	}
	errAlgoNeedsHOTP = &apperr.Error{
		Message:  "--algo requires HOTP or TOTP",
		ExitCode: exitUsage,
	}
	errIssuerRequired = &apperr.Error{Message: "Issuer is required"}
	errSecretRequired = &apperr.Error{Message: "Secret Key is required"}
	errQRPathRequired = &apperr.Error{
		Message:  "--qr requires an image file path",
		ExitCode: exitUsage,
	}
	errUnsupportedImage = &apperr.Error{
		Message: "%s is not a supported image file",
	}

	// Password file & unlock errors.
	errPassFileConflict = &apperr.Error{
		Message:  "--password-file and --password-stdin cannot be used together",
		ExitCode: exitUsage,
	}
	errOpenPassFile    = &apperr.Error{Message: "open password file"}
	errStatPassFile    = &apperr.Error{Message: "stat password file"}
	errReadPassFrom    = &apperr.Error{Message: "read password from %s"}
	errPassFromEmpty   = &apperr.Error{Message: "password from %s is empty"}
	errPassFromTooLong = &apperr.Error{Message: "password from %s exceeds maximum length"}
	errPassFileIsDir   = &apperr.Error{Message: "password file %q is a directory"}

	// QR command errors.
	errQRUsage = &apperr.Error{
		Message:  "specify an authenticator to display (e.g. 'fob qr github:work')",
		ExitCode: exitUsage,
	}
	errQRNotTTY = &apperr.Error{
		Message:  "refusing to write QR code secret to a non-terminal output (use --allow-non-tty)",
		ExitCode: exitUsage,
	}

	// Remove command errors.
	errRemoveUsage = &apperr.Error{
		Message:  "specify an authenticator to remove (e.g. 'fob rm github:work')",
		ExitCode: exitUsage,
	}
	errRemoveCancelled = &apperr.Error{
		Message:  "removal cancelled",
		ExitCode: exitCancelled,
	}
	errRemoveNonInteractive = &apperr.Error{
		Message:  "refusing to remove without confirmation in non-interactive mode (use --yes)",
		ExitCode: exitUsage,
	}
)

func errNoVault(vaultName string) error {
	return errNoVaultTpl.Fmt(enrollmentCommand(vaultName))
}

func errServiceNotFound(query string) error {
	return errServiceNotFoundTpl.Fmt(query)
}

func errAmbiguousMatch(query, labels string) error {
	return errAmbiguousMatchTpl.Fmt(query, labels)
}

func wrapExitCode(code int, err error) error {
	if ae, ok := errors.AsType[*apperr.Error](err); ok {
		return ae.WithExitCode(code)
	}

	return &apperr.Error{Cause: err, ExitCode: code}
}
