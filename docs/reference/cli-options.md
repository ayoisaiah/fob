# Command-Line Options

Run `fob` with no command to launch the interactive TUI. Run `fob --help` or `fob <command> --help` for built-in usage output.

## Global flags

| Flag | Description |
| --- | --- |
| `--vault <name>` | Select the vault to use (default: `default`). |
| `--password` | Prompt for the vault password instead of using the keychain. |
| `--password-file <path>` | Read the vault password from a file (must have mode `0600` on Unix). |
| `--password-stdin` | Read the vault password from stdin. |
| `--version`, `-v` | Print the version and exit. |
| `--help`, `-h` | Show help. |

## TUI startup flags

Only apply when launching `fob` with no subcommand:

| Flag | Short | Description |
| --- | --- | --- |
| `--search` | `-s` | Open the TUI with search focused. |
| `--privacy` | | Hide codes in the TUI until copied or revealed. |

## Accounts

### `fob code <query>`

Generate the current OTP code (TOTP, HOTP, Steam Guard, or Yandex.Key) for an authenticator.

| Flag | Short | Description |
| --- | --- | --- |
| `--copy` | `-c` | Copy the code to the clipboard (requires a single match). |
| `--raw` | `-r` | Print only the unformatted code (requires a single match). |
| `--json` | | Output matches as JSON (cannot be combined with `--raw`). |
| `--next` | `-n` | Generate the next code instead of the current one. |
| `--min-validity <duration>` | | Wait for the next code if remaining validity is shorter. |

### `fob new [<issuer>[:<account>]]`

Alias: `add`. Add a new authenticator (TOTP, HOTP, Steam Guard, or Yandex.Key).

| Flag | Short | Description |
| --- | --- | --- |
| `--type <name>` | `-t` | OTP type (`totp`, `hotp`, `steam`, or `yandex`). |
| `--algo <name>` | `-a` | Hashing algorithm (`SHA1`, `SHA256`, or `SHA512`). |
| `--digits <n>` | `-d` | Number of digits (`6`, `7`, or `8`; `5` for `steam`). |
| `--period <seconds>` | `-p` | Time period in seconds between rotations. |
| `--counter <n>` | | Initial counter value for HOTP authenticators. |
| `--pin <pin>` | | PIN for Yandex authenticators. |
| `--qr <file>` | | Read authenticator from a QR code image file. |
| `--force` | | Overwrite an existing authenticator. |
| `--yes` | `-y` | Skip interactive confirmation. |

### `fob edit <query>`

Change an authenticator's OTP settings. Requires one authenticator and at least one OTP setting flag.

| Flag | Short | Description |
| --- | --- | --- |
| `--type <name>` | `-t` | OTP type (`totp`, `hotp`, `steam`, or `yandex`). |
| `--algo <name>` | `-a` | Hashing algorithm (`SHA1`, `SHA256`, or `SHA512`). |
| `--digits <n>` | `-d` | Number of digits (`6`, `7`, or `8`; `5` for `steam`). |
| `--period <seconds>` | `-p` | Time period in seconds between rotations. |
| `--counter <n>` | | Counter value for HOTP authenticators. |
| `--pin <pin>` | | PIN for Yandex authenticators. |
| `--yes` | `-y` | Skip interactive confirmation. |

### `fob ls`

Alias: `list`. List stored authenticators.

| Flag | Description |
| --- | --- |
| `--json` | Output as JSON (secrets omitted). |

### `fob mv [<issuer>[:<account>]] [<new-issuer>[:<new-account>]]`

Alias: `rename`. Rename an authenticator, or move one (or more interactively) to another vault with `--to-vault`.

| Flag | Description |
| --- | --- |
| `--to-vault <name>` | Move the authenticator to another vault instead of renaming it. |

### `fob rm <issuer>[:<account>]`

Alias: `remove`. Remove an authenticator from the vault.

| Flag | Short | Description |
| --- | --- | --- |
| `--yes` | `-y` | Skip interactive confirmation. |

### `fob qr <issuer>[:<account>]`

Display a scannable QR code for an authenticator in the alternate screen.

| Flag | Description |
| --- | --- |
| `--allow-non-tty` | Allow writing QR code output to a non-terminal. |

## Backups

### `fob import FILE... | -`

Import authenticators from a backup file, stdin (`-`), or one or more QR code images.

| Flag | Short | Description |
| --- | --- | --- |
| `--format <name>` | `-F` | Backup format (`auto`, `otpauth`, `stratum`, `aegis`, `2fas`, `google`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `fob`). |
| `--strict` | | Fail and import nothing if any entry would be left out or renamed. |
| `--dry-run` | | Validate the backup without modifying your vault. |
| `--compare` | | Compare entries against the vault without modifying it (implies `--dry-run`). |
| `--interactive` | `-i` | Interactively select accounts to import. |
| `--json` | | Output as JSON (only supported with `--dry-run` or `--compare`). |

### `fob export [<issuer>[:<account>] ...]`

Export all or matching authenticators in a backup format.

| Flag | Short | Description |
| --- | --- | --- |
| `--format <name>` | `-F` | Export format (`otpauth`, `stratum`, `aegis`, `2fas`, `google`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `fob`). Default: `fob`. |
| `--output <path>` | `-o` | Write export to a file instead of stdout. |
| `--unencrypted` | | Export unencrypted plaintext secrets (when supported by the format: `fob`, `aegis`, `andotp`, `ente`). |
| `--force` | | Allow overwriting an existing output file. |
| `--allow-tty` | | Allow writing plaintext secrets to a terminal. |
| `--yes` | `-y` | Skip the plaintext export confirmation. |

## Management

### `fob vault`

Manage vaults, master passwords, and OS keychain unlock.

| Subcommand | Description |
| --- | --- |
| `fob vault ls [--json]` | List available vaults (alias: `list`). |
| `fob vault passwd` | Change the master password for a vault. |
| `fob vault keychain enable` | Enable automatic unlock with the OS keychain. |
| `fob vault keychain disable` | Disable automatic unlock (requires current vault password). |
| `fob vault keychain status [--json]` | Check whether the OS keychain can unlock the vault. |

### `fob config`

Manage `fob` configuration.

| Subcommand | Description |
| --- | --- |
| `fob config init` | Write a default `config.yaml` if it does not exist. |
| `fob config edit` | Open `config.yaml` in `$VISUAL` or `$EDITOR` and validate after editing. |
| `fob config path` | Print the path to `config.yaml`. |
| `fob config check` | Validate `config.yaml` and report any errors. |

### `fob completion <shell>`

Generate shell completion scripts for `bash`, `zsh`, `fish`, or `powershell`.
