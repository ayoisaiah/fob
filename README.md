# fob

`fob` generates TOTP 2FA codes without breaking your terminal flow. It works as both a pipe-friendly CLI tool for scripts and a searchable TUI for daily use.

## Installation

### From source (Go 1.27.5+)

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

### Prebuilt binaries

Download the archive for Linux or macOS (`amd64` / `arm64`) from [GitHub Releases](https://github.com/ayoisaiah/fob/releases), verify against `checksums.txt`, and place `fob` in your `PATH`.

## Quickstart

### 1. Enroll an account

**Interactive or clipboard import (recommended):**

Copy a QR code image or `otpauth://totp/...` URI to your clipboard, then run:

```sh
fob new
```

If nothing is in your clipboard (or clipboard is unavailable), `fob` falls back to masked interactive prompts.

**Via stdin:**

```sh
fob new github:work < secret.txt
```

Optional flags: `--digits` (`6`–`8`), `--period` (seconds, default `30`), `--algo` (`SHA1`, `SHA256`, `SHA512`), `--force` (overwrite existing).

### Import & Export backups

`fob` supports plaintext migration and backup across multiple formats:

* `otpauth` — one `otpauth://totp/...` URI per line
* `stratum` — Stratum / Authenticator Pro plaintext JSON
* `aegis` — Aegis Authenticator plaintext JSON
* `2fas` — 2FAS (`.2fas`) plaintext JSON
* `google` — Google Authenticator `otpauth-migration://offline?data=...` URIs
* `bitwarden` — Bitwarden unencrypted JSON
* `fob` — `fob` native JSON (preserves pins and creation timestamps)

Encrypted third-party exports are unsupported.

```sh
# Validate a file without opening your vault (format is auto-detected)
fob import --dry-run backup.json

# Import from a file or stdin, optionally specifying format or skipping duplicates
fob import backup.txt
fob import --format aegis --skip-duplicates - < aegis-export.json

# Export accounts (prompts for confirmation; pass --yes in scripts)
fob export --format fob --output backup.json
fob export --format otpauth --yes --output accounts.txt
```

When stdin carries a backup or secret, fob prompts for the password on the controlling terminal. For unattended use, provide `FOB_PASS` through a secret manager.

The preview checks the file for invalid TOTP entries and duplicates. The actual import also checks your vault. A conflicting label or secret stops the entire batch without overwriting accounts unless `--skip-duplicates` is passed. The summary counts skipped duplicates and non-TOTP entries. URI entries without explicit settings use SHA-1, six digits and a 30-second period.

When the output file exists, fob asks before replacing it, even with `--yes`. Use `--force` to skip both confirmations. The default and named vault paths are reserved and cannot be used as export destinations, even with `--force`. Google Authenticator exports require six or eight digits and a 30-second period. Import all parts of a Google migration together.

Treat a plaintext export like the original secret keys. Keep it private (`fob export --output` writes files with `0600` permissions) and remove it once you have verified your codes and secured a backup.

### 2. Generate codes

```sh
# Human-readable table for all matching accounts
fob github
# github:personal    482 913    24s
# github:work        195 042    24s

# Raw code for scripting (requires unambiguous match)
fob github:work --raw
# 195042

# Copy code to clipboard (requires unambiguous match)
fob github:work --copy
```

### 3. Manage accounts

```sh
# Launch the searchable TUI
fob

# List enrolled accounts without revealing codes
fob ls

# Remove an account (prompts for confirmation; pass --force to skip)
fob rm github:work
```

### TUI keybindings

* `↑`/`k`, `↓`/`j` — navigate accounts
* `/` — search issuer or account. Type to filter, use arrows to move and press `enter` to copy. `esc` clears the query, then leaves search when empty.
* `enter` or `c` — copy the current code
* `n` — copy the next code
* `p` — pin or unpin the selected account in the vault
* `l` — lock the vault immediately
* `?` — expand or collapse help
* `q` / `ctrl+c` — quit

While searching, letter keys type into the search box. The TUI clears a copied code after 20 seconds if fob is still running and the clipboard still contains that code.

## Configuration & Vault Storage

* **Vault file:** `$XDG_DATA_HOME/fob/vault.enc` (typically `~/.local/share/fob/vault.enc` on Linux, `~/Library/Application Support/fob/vault.enc` on macOS)
* **Config file:** `$XDG_CONFIG_HOME/fob/config.yaml`
* **Password env var:** Set `FOB_PASS` for non-interactive/scripted usage (be mindful of shell history).

### Automatic locking

The TUI locks after five minutes without keyboard input. The header shows the remaining time in minutes, then seconds during the final minute. Press `l` outside search to lock immediately. Type the active vault’s password and press Enter to unlock, or press Esc to quit. Unlocking always prompts, even if you launched fob with `FOB_PASS`.

Set the top-level `auto_lock` and `clipboard_clear` durations in `config.yaml` to change the lock timeout or clipboard auto-clear delay (default `1m0s`). Use `0` to disable either timer. Manual locking still works.

```yaml
auto_lock: 5m
clipboard_clear: 60s
```

Locking releases the decrypted account list and clears the vault’s derived key. A pending clipboard clear still runs on its original schedule while fob is open. The lock protects the running TUI only. If you export `FOB_PASS`, another invocation can still use it to open the vault.

### Named vaults

Every command uses `default` unless you select a different vault with `--vault`. No configuration or migration is required. The header shows the active vault and build version.

```sh
fob                       # Open default
fob --vault work new      # Create work on first enrollment
fob --vault work          # Open work
fob --vault work ls       # List accounts in work
fob vaults                # List existing vault names
```

Each vault has its own accounts, pins and password. The existing `FOB_PASS` variable applies to whichever vault you select. Names are lowercased and can contain up to 64 ASCII letters, digits, underscores or hyphens, starting with a letter or digit.

The default vault remains in `vault.enc`. Named vaults use `vault-<name>.enc` in the same directory, so their names are visible without unlocking them. Include each file in your backups.

### Issuer icons

The TUI uses [Nerd Fonts](https://www.nerdfonts.com/) for issuer icons. Select a Nerd Font Mono in your terminal for single-cell icons. fob matches issuer names locally and shows a key for unknown services. Icons are decorative and do not verify the issuer.

To hide icons, set this top-level option in `$XDG_CONFIG_HOME/fob/config.yaml`:

```yaml
icons: false
```

## Security Model & Backups

* **Secret handling** — Prefer masked prompts. Shell history and process listings can expose secrets passed as arguments. Child processes can inherit `FOB_PASS`. Clipboard managers may retain copied codes, QR images and enrollment URIs.
* **Encryption:** Secrets are encrypted at rest with AES-256-GCM. Keys are derived from your master password using Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) with a random 16-byte salt per vault. The versioned header (`FOBV`) is authenticated as GCM Additional Authenticated Data (AAD).
* **Concurrency & Atomic Writes:** Saves acquire an exclusive file lock and write atomically via `CreateTemp` -> `Sync` -> `Rename`.
* **Backup & Recovery:** Back up `vault.enc` to a secure location. Restoring on another machine is as simple as copying `vault.enc` to `$XDG_DATA_HOME/fob/vault.enc` and unlocking with your master password.
* **Password Loss:** There is no password recovery mechanism. If you forget your master password, the vault cannot be decrypted.
* **Limitations:** `fob` v0.1 supports TOTP only (HOTP, Steam Guard, and cloud sync are out of scope).

## Licence

MIT — see [LICENCE](LICENCE).
