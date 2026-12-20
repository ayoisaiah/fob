# Changelog

## v0.3.0 (2026-12-20)

### Breaking

- Renamed config key `smart_copy` to `min_validity` to match the `--min-validity` CLI flag.
- Removed config key `defaults.type` (`fob` is TOTP-only).
- Dropped command aliases `delete` (use `rm` or `remove`), `password`, and `change-password` (use `passwd`).
- Trimmed backup format aliases to one each: dropped `uris` (keep `uri`), `authenticatorpro` (keep `authenticator-pro`), and `google-auth` (keep `otpauth-migration`).
- Removed legacy v0.2.0 vault and backup migration shims.
- Vaults with more than one password slot are now rejected as corrupt to prevent repeated Argon2id derivations on crafted files.

### Features

- **Account management in TUI:** Add (`a`) and delete (`d`) accounts directly inside the TUI alongside editing (`e`).
- **Cross-vault moves & selective import/export:** Move accounts between vaults with `fob mv <query> --to-vault <name>`, interactively select accounts to import with `fob import --interactive` (`-i`), preview imports against your vault with `fob import --dry-run --compare`, and filter exports by account query (`fob export [<issuer>[:<account>] ...]`).
- **QR code import & display:** Added QR code image file support (PNG, JPEG, GIF) to `fob new <image>` and `fob import <image...>`, including multi-part Google Authenticator `otpauth-migration://` QR batches. Added `fob qr <query>` (displayed on the alternate screen, refusing non-TTY output unless `--force` is passed) and the `Q` TUI shortcut to display a scannable QR code.
- **JSON output & config check:** Added `--json` output to `fob <query>` (cannot be combined with `--raw`), `fob ls` (omitting secrets), and `fob vaults`. Added `fob config check` to validate `config.yaml`.
- **Light & dark themes:** Added `theme` config option (`auto`, `dark`, `light`) with automatic terminal background detection, plus expanded Nerd Font issuer icon coverage.
- **Small terminal layout & copy feedback:** Improved TUI layout for small terminals (dropped the TTL column) and moved copy confirmation to a row-gutter checkmark that stays visible until the code expires.
- **Unix install script:** Added `install.sh` for one-line `curl` installation on Linux and macOS.

### Security & Fixes

- Tightened secret clearing, child-process environment scrubbing (stripping password env vars), and import/OTP input bounds.
- Preserved TUI settings across vault lock and tightened clipboard handling.
- Batched source removal and added preflight checks for `fob mv --to-vault`.

## v0.2.0 (2026-12-19)

### Breaking

- **Vault format v3:** Vaults created with `fob` v0.1 (format v2) cannot be opened directly in v0.2. Export your accounts with v0.1 (`fob export`) and import them into v0.2 (`fob import`).

### Features

- **Vault format v3 & OS keychain:** Key-slot architecture with optional automatic unlock via the OS keychain (`fob keychain enable`, `disable`, `status`), plus `--password` to force a master password prompt.
- **Seamless vault switching:** Interactive TUI vault switcher (`v`, enabled when multiple vaults exist), `FOB_VAULT` environment variable, and `default_vault` config option (`--vault` > `FOB_VAULT` > `default_vault` > `default`). Switching locks the previous vault and wipes its secrets from memory.
- **Account management & password change:** Change vault passwords (`fob passwd`), rename accounts (`fob mv`), and edit accounts directly in the TUI (`e`).
- **Config subcommand:** Manage configuration explicitly with `fob config init`, `fob config edit` (with post-edit validation), and `fob config path`. `config.yaml` is no longer created as a side effect of read-only commands like `fob ls`.
- **Encrypted backups:** Encrypted `fob` and Aegis backup support for import and export; exports are encrypted by default with a warning for unencrypted output.
- **Smart copy & clipboard hygiene:** Wait for the next code window when remaining validity is below `smart_copy` (default `5s`, or `--min-validity` in CLI), Unix clipboard fallback, and a `30s` default `clipboard_clear`.
- **Search, navigation & CLI matching:** Full-label, multi-word, and fuzzy TUI search, `--search` / `search_on_start`, custom pin ordering (`J`/`K`) with `1`–`9` copy shortcuts, `gg`/`home` and `G`/`end` jumps, and tiered exact matching with distinct exit codes in the CLI.
- **Privacy mode & header notifications:** Privacy mode (`h`, `--privacy`, `privacy_mode`) to mask unselected or all codes, live-updating copy notifications in the header (`valid for Xs` / `valid in Xs`) persisting until code expiry, and `y copy & quit` in the sidebar.
- **Localization & Windows support:** Localized UI strings and custom CLI help, translated READMEs, CGO-free Windows builds (`amd64`, `arm64`) with `LockFileEx` locking, Linux packages (`deb`, `rpm`, `apk`, `archlinux`), and nightly releases.

### Fixes

- **Actionable lock & conflict errors:** Lock and `ErrVaultChanged` errors now name the lock file path and explain the next step to recover.
- **Windows crash-safe locking:** Replaced `O_EXCL` lockfiles on Windows with `LockFileEx`, which the OS releases automatically if a process exits or crashes.

## v0.1.0 (2026-12-13)

Initial release of `fob`.

### Features

- **Encrypted TOTP vault:** AES-256-GCM encryption with Argon2id key derivation (`time=3`, `memory=64 MiB`, `threads=4`), exclusive file locking, and atomic writes.
- **CLI & searchable TUI:** Generate codes from the command line (`fob <query>`, `--raw`, `--copy`), list/remove accounts (`fob ls`, `fob rm`), or launch the interactive TUI (`fob`) with live filtering, pinning, and Nerd Font issuer icons.
- **Account enrollment:** Enroll accounts from clipboard QR code images, `otpauth://` URIs, stdin, or masked interactive prompts (`fob new`).
- **Multi-format import & export:** Plaintext import and export (`fob import`, `fob export`) for `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration://`), `bitwarden`, and `fob` JSON, with `--dry-run` validation and vault-path overwrite protection.
- **Named vaults:** Isolate accounts in separate vaults (`--vault <name>`, `fob vaults`).
- **Auto-lock & clipboard hygiene:** Automatic TUI inactivity lock (`auto_lock`, default `5m`), manual lock (`l`), and configurable clipboard auto-clear (`clipboard_clear`, default `60s`).
- **Prebuilt releases:** Native Linux (`amd64`, `arm64`), macOS (`amd64`, `arm64`), and Windows (`amd64`, `arm64`) archives via GoReleaser.
