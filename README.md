# fob

`fob` generates TOTP 2FA codes in your terminal. It provides both a pipe-friendly CLI for scripts and a searchable TUI for interactive use.

![fob TUI](docs/screenshot.png)

## Installation

Download a prebuilt archive for Linux, macOS, or Windows (`amd64` / `arm64`) from [GitHub Releases](https://github.com/ayoisaiah/fob/releases), or install from source (Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

## Quickstart

### Enroll an account

Copy a QR code image or `otpauth://totp/...` URI to your clipboard and run:

```sh
fob new
```

If the clipboard is empty or unavailable, `fob` falls back to masked prompts. You can also pipe a secret via stdin:

```sh
fob new github:work < secret.txt
```

In `issuer:account`, the issuer can contain up to 32 characters and the optional account up to 64. These limits also apply to imports, renames, and edits.

Flags: `--digits` (`6`–`8`), `--period` (seconds, default `30`), `--algo` (`SHA1`, `SHA256`, `SHA512`), `--force`.

### Generate codes

```sh
fob github                # Table of matching accounts
fob github:work --raw     # Raw code for scripting (exact match)
fob github:work --copy    # Copy code to clipboard (exact match)
```

### Manage accounts & vaults

```sh
fob                       # Launch the interactive TUI
fob ls                    # List enrolled accounts
fob rm github:work        # Remove an account
fob --vault work          # Use a named vault (created on first enrollment)
fob vaults                # List existing vaults
```

### Import & export

Plaintext import/export supports `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration://`), `bitwarden`, and `fob` JSON:

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format otpauth --yes --output accounts.txt
```

## TUI Keybindings

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `/` | Filter accounts (`esc` clears, then exits search) |
| `enter` / `c` | Copy current code |
| `n` | Copy next code |
| `p` | Pin or unpin account |
| `l` | Lock vault immediately |
| `?` | Toggle full help |
| `q` / `ctrl+c` | Quit |

Copied codes are cleared from the clipboard after `clipboard_clear` (default `60s`) if `fob` is still running and the clipboard still holds that code.

## Configuration & Storage

- **Vaults:** `$XDG_DATA_HOME/fob/` (`vault.enc` for `default`, `vault-<name>.enc` for named vaults)
- **Config:** `$XDG_CONFIG_HOME/fob/config.yaml`
- **Password env var:** `FOB_PASS` for non-interactive/scripted runs (interactive unlock always prompts)

Example `config.yaml`:

```yaml
auto_lock: 5m         # Lock TUI after inactivity (0 to disable)
clipboard_clear: 60s  # Clear copied TOTP codes after delay (0 to disable)
icons: true           # Show Nerd Font issuer icons in the TUI
```

## Security

- **Encryption:** AES-256-GCM with Argon2id key derivation (`time=3`, `memory=64 MiB`, `threads=4`) and a random 16-byte salt per vault.
- **Atomic writes:** Vault updates use an exclusive file lock and atomic `CreateTemp` -> `Sync` -> `Rename`.
- **Backups:** Keep `vault.enc` (and any `vault-<name>.enc` files) backed up; there is no password recovery.
- **Scope:** TOTP only (HOTP, Steam Guard, and cloud sync are not supported).

## Licence

MIT — see [LICENCE](LICENCE).
