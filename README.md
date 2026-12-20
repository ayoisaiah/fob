**Read this in other languages:** [Deutsch](i18n/README.de.md) | [Español](i18n/README.es.md) | [Français](i18n/README.fr.md) | [Português](i18n/README.pt.md) | [Русский](i18n/README.ru.md) | [繁體中文](i18n/README.zh.md) | [Tiếng Việt](i18n/README.vi.md)

<p align="center">
   <img src="docs/fob.png" width="276" height="108" alt="fob">
</p>

<p align="center">
   <a href="https://makeapullrequest.com"><img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg?style=flat" alt="PRs welcome"></a>
   <a href="https://github.com/ayoisaiah/fob/actions/workflows/test.yml"><img src="https://github.com/ayoisaiah/fob/actions/workflows/test.yml/badge.svg" alt="GitHub Actions"></a>
   <a href="https://go.dev"><img src="https://img.shields.io/badge/Made%20with-Go-1f425f.svg" alt="made-with-Go"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/ayoisaiah/fob.svg" alt="Go.mod version"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/LICENCE"><img src="https://img.shields.io/github/license/ayoisaiah/fob.svg" alt="LICENCE"></a>
   <a href="https://github.com/ayoisaiah/fob/releases/"><img src="https://img.shields.io/github/release/ayoisaiah/fob.svg" alt="Latest release"></a>
</p>

<h1 align="center">fob - TOTP Authenticator for the Terminal</h1>

`fob` generates TOTP 2FA codes in your terminal. It provides both a pipe-friendly CLI for scripts and a searchable TUI for interactive use.

![fob TUI](docs/screenshot.png)

## Installation

Install on Linux or macOS with:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Or download a prebuilt archive for Linux, macOS, or Windows (`amd64` / `arm64`) from [GitHub Releases](https://github.com/ayoisaiah/fob/releases), or install from source (Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Linux releases also include Debian (`.deb`), RPM (`.rpm`), Alpine (`.apk`), and Arch Linux (`.pkg.tar.zst`) packages for both architectures.

For unreleased changes, download the [nightly build](https://github.com/ayoisaiah/fob/releases/tag/nightly). It updates on code pushes to `master` and may contain bugs.

## Quickstart

### Enroll an account

Copy a QR code image or `otpauth://totp/...` URI to your clipboard and run:

```sh
fob new
fob new qr.png            # Or pass a PNG/JPEG/GIF QR code image directly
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
fob                       # Launch the interactive TUI (supports --search, --privacy)
fob ls                    # List enrolled accounts (--json for structured output)
fob qr github:work        # Display a scannable QR code in the terminal
fob mv github:work gh:w   # Rename an account without re-enrolling
fob rm github:work        # Remove an account
fob --vault work          # Use a named vault (created on first enrollment)
fob vaults                # List existing vaults (--json for structured output)
fob config init           # Write a default config.yaml
fob config edit           # Edit config.yaml with post-edit validation
fob config path           # Print the path to config.yaml
```

Shell completions are built in via `fob completion bash|zsh|fish|powershell`.

### Unlock with the OS keychain

After creating a vault, you can enable automatic unlock for your current OS account. Other programs running as you may be able to read the stored key while your session is unlocked.

```sh
fob keychain enable
fob keychain status
fob keychain disable
fob --password ls         # Bypass the keychain for one command
fob passwd                # Change the vault password
```

Use `fob --vault work keychain enable` for a named vault. To disable automatic unlock, enter your current vault password when prompted or supply it through `FOB_PASS`. Linux requires `secret-tool` and a running Secret Service.

### Import & export

Import and export support `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration`), `bitwarden`, and `fob` JSON. Exports are encrypted by default for `fob` and `aegis`; use `--unencrypted` for plaintext output.

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import part1.png part2.jpg   # Import Google migration QR screenshots (PNG/JPEG/GIF)
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format otpauth --unencrypted --yes --output accounts.txt
```

## TUI Keybindings

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `gg` / `home`, `G` / `end` | Jump to top / bottom |
| `/` | Filter accounts (`esc` clears, then exits search) |
| `enter` / `c` | Copy current code |
| `y` | Copy current code and quit |
| `n` | Copy next code |
| `p` | Pin or unpin account |
| `J` / `K` | Reorder pinned accounts (`1`–`9` copy pinned) |
| `e` | Edit account |
| `Q` | Show QR code |
| `v` | Switch vault (when multiple vaults exist) |
| `h` | Toggle privacy mode |
| `l` | Lock vault immediately |
| `?` | Toggle full help |
| `q` / `ctrl+c` | Quit |

Copied codes are cleared from the clipboard after `clipboard_clear` (default `30s`) if `fob` is still running and the clipboard still holds that code.

## Configuration & Storage

- **Vaults:** `$XDG_DATA_HOME/fob/` (`vault.enc` for `default`, `vault-<name>.enc` for named vaults)
- **Config:** `$XDG_CONFIG_HOME/fob/config.yaml` (created explicitly via `fob config init`)
- **Vault selection:** `--vault` > `FOB_VAULT` > `default_vault` > `default`
- **Env vars:** `FOB_VAULT`, `FOB_PASS` (takes precedence over the keychain), `FOB_NEW_PASS`, `FOB_BACKUP_PASS`

Example `config.yaml`:

```yaml
default_vault: default  # Default vault when --vault and FOB_VAULT are unset
auto_lock: 5m           # Lock TUI after inactivity (0 to disable)
clipboard_clear: 30s    # Clear copied TOTP codes after delay (0 to disable)
min_validity: 5s        # Wait for next code if remaining validity is shorter
icons: true             # Show Nerd Font issuer icons in the TUI
search_on_start: false  # Focus search when launching the TUI
privacy_mode: false     # Mask unselected or all codes in the TUI
```

## Security

- **Encryption:** AES-256-GCM with Argon2id key derivation (`time=3`, `memory=64 MiB`, `threads=4`) and a random 16-byte salt per vault.
- **Atomic writes:** Vault updates use an exclusive file lock and atomic `CreateTemp` -> `Sync` -> `Rename`.
- **Backups:** Keep `vault.enc` (and any `vault-<name>.enc` files) backed up; there is no password recovery.
- **Scope:** TOTP only (HOTP, Steam Guard, and cloud sync are not supported).

## Licence

MIT — see [LICENCE](LICENCE).
