# Changelog

## 0.5.0 (2026-12-24)

This release adds encrypted Stratum / Authenticator Pro backup support, fixes encrypted Ente Auth compatibility, fixes Yandex.Key code generation for full 26-byte secrets, aligns Bitwarden export and import with Bitwarden's Steam format, and keeps imports running past invalid entries with clearer reporting.

### Breaking changes

- Removed `--skip-duplicates` from `fob import`; skipping duplicate secrets is now the default.
- `fob import` now succeeds when some entries are left out as invalid, reporting each one instead of aborting the whole import (use `--strict` to abort if any entry would be left out or renamed).
- `fob export --format stratum` is encrypted by default. Use `--unencrypted` for the old behaviour.
- The vault folder can no longer be a symlink on macOS or Linux.
- After `fob vault passwd`, run `fob vault keychain enable` again on other machines.
- fob rejects `otpauth://hotp` links without a `counter` parameter.
- Bitwarden export refuses HOTP and Yandex accounts.

### Features

- Added encrypted Stratum / Authenticator Pro backup support for import and export, including importing older encrypted Authenticator Pro backups.
- Added `--strict` to `fob import` to abort without modifying the vault if any entry would be left out or renamed.
- Renamed colliding account names with different secrets during import (`GitHub:ayo (2)` or `GitHub:2`) and included `renamed` and `left_out` details in `--json` output.

### Security and fixes

- Fixed encrypted Ente Auth backup import and export to work with Ente Auth, including backups encrypted with higher Argon2id memory limits.
- `fob mv --to-vault` keeps moved pins in order after the destination vault's existing pins.
- Skipped entries in the KeePassXC XML Recycle Bin and reported unsupported OTP fields instead of silently dropping them.
- Fixed Yandex.Key code generation to use the first 16 bytes of a 26-byte enrollment secret and reject other lengths. Saved 26-byte secrets are shortened in memory when a vault opens.
- Wrote default Steam Guard accounts as `steam://SECRET` in Bitwarden exports, imported `steam://` entries from Bitwarden, and kept reading legacy `otpauth://steam/...` exports.
- Skipped counter-based accounts in the TUI countdown.
- Refused to overwrite existing export files without `--force`, and checked export destinations before prompting for a password.
- Raised issuer and account length limits to 256 characters and truncated long names only on screen.
- Rotated the vault data encryption key and replaced this machine's keychain credential on `fob vault passwd`.
- Added a 30-second timeout with slow-keychain notices, read-back verification after saving, cleanup after interrupted writes, and Linux `$XDG_RUNTIME_DIR/bus` fallback for OS keychain commands.
- Added a 5-second timeout to vault file locking so locked vaults return exit code `8` instead of hanging.
- Stopped read-only commands from creating directories and rejected non-directories for the vault directory.
- Fixed TUI search box resizing while dialogs are open, required confirmation in the account picker, and ignored unrelated clipboard images.
- Reported stdin read errors in `fob new`.

## 0.4.0 (2026-12-21)

This release expands `fob` beyond TOTP to support HOTP, Steam Guard, and Yandex.Key, adds four more backup formats, reorganizes vault commands under `fob vault`, and fixes several CLI, TUI, and security issues.

### Breaking changes

- Moved code lookup to `fob code [OPTIONS] [QUERY]` (running `fob` with a positional query now directs you to `fob code`).
- Grouped vault management subcommands under `fob vault` (`fob vault ls`, `fob vault passwd`, `fob vault keychain`).
- Removed mOTP support.

### Features

- Added support for HOTP, Steam Guard, and Yandex.Key OTP schemes alongside TOTP.
- Added `fob edit <query>` and added `--type`, `--counter`, and `--pin` flags to `fob new` for configuring OTP schemes.
- Added import/export support for `ente`, `freeotp`, `andotp`, and `keepassxc` backups.
- Added clipboard auto-clearing for `fob code --copy` and when quitting the TUI (`y`, `q`, `ctrl+c`).
- Added Vietnamese (`vi`) and Arabic (`ar`) translations and filled missing keys across all locales.

### Security and fixes

- Fixed `fob mv --to-vault` re-reading consumed `--password-stdin` or silently reusing `--password-file` for the destination vault.
- Fixed `fob code <query>` incrementing HOTP counters on plain display; counters now advance only on `--copy` or single-match `--raw`.
- Checked `--min-validity` across mixed code periods instead of assuming a single rotation period.
- Kept clipboard cleanup active across vault transitions, ignored stale clear timers when copying the same code twice, and left copied codes untouched (with a warning) when scheduling cleanup fails.
- Preserved pin order when restoring backups and placed imported pins after existing vault pins.
- Fixed wrapped TUI dialogs trimming content too aggressively.
- Refused plaintext `fob export` to a terminal unless `--force` is passed.
- Enforced Windows file ACL checks on `--password-file`.
- Enforced a tighter Argon2 budget (`time <= 4`, `memory <= 256 MiB`) when parsing encrypted `fob` backups before prompting.
- Fixed the PIN input not updating when applying a theme in the TUI edit form.
- Fixed `fob new` confirmation displaying `Period: 0s` instead of `Counter` for HOTP entries.

## 0.3.0 (2026-12-20)

This release fills in the day-to-day account management gaps in both the TUI and CLI, adds QR code import and display, and cleans up a few rough edges around config and terminal rendering. It also includes a handful of breaking config and alias cleanups.

### Breaking changes

- Renamed the `smart_copy` config key to `min_validity` so it matches the `--min-validity` CLI flag.
- Removed `defaults.type` from the config since `fob` only supports TOTP.
- Dropped redundant command aliases: `delete` (use `rm` or `remove`), `password`, and `change-password` (use `passwd`).
- Kept one alias per backup format: dropped `uris` (use `uri`), `authenticatorpro` (use `authenticator-pro`), and `google-auth` (use `otpauth-migration`).
- Vaults with more than one password slot are now rejected as corrupt.

### Features

- You can now add (`a`) and delete (`d`) accounts directly in the TUI, alongside editing (`e`).
- Move accounts between vaults with `fob mv <query> --to-vault <name>`. If a move fails, the source vault is left untouched.
- Pick which accounts to import interactively with `fob import --interactive` (`-i`), preview what would change against your vault with `fob import --dry-run --compare`, and export a subset of accounts with `fob export [<issuer>[:<account>] ...]`.
- `fob new <image>` and `fob import <image...>` now read QR code image files (PNG, JPEG, and GIF), including multi-part Google Authenticator `otpauth-migration://` batches.
- Display a scannable QR code for an account with `fob qr <query>` or by pressing `Q` in the TUI. Both use the alternate screen so the secret does not stay in terminal scrollback, and `fob qr` refuses non-terminal output unless you pass `--force`.
- Added `--json` output to `fob <query>` (cannot be combined with `--raw`), `fob ls` (secrets omitted), and `fob vaults`.
- Added `fob config check` to validate `config.yaml`.
- Added a `theme` config option (`auto`, `dark`, `light`) with automatic terminal background detection, and expanded Nerd Font issuer icon coverage.
- Reworked the TUI layout for small terminals (dropping the TTL column) and moved copy confirmation to a row-gutter checkmark that stays visible until the code expires.
- Added `install.sh` for one-line `curl` installation on Linux and macOS.

### Fixes and polish

- Copying another account while waiting on `min_validity` now cancels the earlier wait instead of letting the old timer overwrite your clipboard or quit.
- Privacy mode and waiting notifications now render in a neutral color with a `◉` status dot instead of red.
- Replaced the `"Vault "` header label with a dim `🔑` icon and dimmed the vault name to match the rest of the header.
- Shortened the wrong-password unlock message from `"Incorrect password or damaged vault"` to `"Incorrect password"`.
- Improved secret handling in memory, stopped passing password environment variables to child processes, and tightened size limits on import and OTP inputs.
- Preserved TUI session settings across vault lock and fixed clipboard edge cases.

## 0.2.0 (2026-12-19)

`fob` 0.2 introduces vault format v3 with OS keychain unlock, interactive vault switching, encrypted backups, and better search and navigation in the TUI. It also adds crash-safe Windows locking and Linux distro packages.

### Breaking changes

- Vault format v3 is not compatible with vaults created in v0.1 (format v2).

### Features

- Optional automatic unlock via the OS keychain (`fob keychain enable`, `disable`, `status`). Pass `--password` to force a master password prompt.
- Switch vaults inside the TUI with `v` (shown when you have more than one vault), or set `FOB_VAULT` or `default_vault` in config. Precedence is `--vault` > `FOB_VAULT` > `default_vault` > `default`. Switching locks the previous vault and wipes its secrets from memory.
- Change vault passwords with `fob passwd`, rename accounts with `fob mv`, and edit accounts in the TUI with `e`.
- Added explicit config management with `fob config init`, `fob config edit` (validated after editing), and `fob config path`. Read-only commands like `fob ls` no longer create `config.yaml` as a side effect.
- Added encrypted `fob` and Aegis backup support for import and export. Exports are encrypted by default and warn when writing plaintext.
- Smart copy waits for the next code window when remaining validity is below `smart_copy` (default `5s`, or `--min-validity` in the CLI). Added a Unix clipboard fallback and lowered the default `clipboard_clear` to `30s`.
- TUI search now supports full-label, multi-word, and fuzzy matching. Added `--search` / `search_on_start`, custom pin reordering (`J`/`K`) with `1`-`9` copy shortcuts, `gg`/`home` and `G`/`end` jumps, and exact matching with distinct exit codes in the CLI.
- Added privacy mode (`h`, `--privacy`, `privacy_mode`) to mask unselected or all codes, live-updating copy notifications in the header (`valid for Xs` / `valid in Xs`), and `y` to copy and quit.
- Added localized UI strings, custom CLI help, translated READMEs, Windows builds (`amd64`, `arm64`), Linux packages (`deb`, `rpm`, `apk`, `archlinux`), and nightly releases.

### Fixes

- Lock and `ErrVaultChanged` errors now include the lock file path and explain how to recover.
- On Windows, vault locks are now released automatically if a process exits or crashes.

## 0.1.0 (2026-12-13)

Initial release of `fob`.

### Features

- Encrypted TOTP vault using AES-256-GCM and Argon2id (`time=3`, `memory=64 MiB`, `threads=4`), with file locking and atomic writes.
- CLI (`fob <query>`, `--raw`, `--copy`, `fob ls`, `fob rm`) and a searchable TUI with live filtering, pinning, and Nerd Font issuer icons.
- Enroll accounts from clipboard QR code images, `otpauth://` URIs, stdin, or masked interactive prompts via `fob new`.
- Plaintext import and export (`fob import`, `fob export`) for `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration://`), `bitwarden`, and `fob` JSON, with `--dry-run` validation and vault-path overwrite protection.
- Isolate accounts across named vaults with `--vault <name>` and `fob vaults`.
- Automatic TUI inactivity lock (`auto_lock`, default `5m`), manual lock (`l`), and configurable clipboard auto-clear (`clipboard_clear`, default `60s`).
- Prebuilt Linux (`amd64`, `arm64`), macOS (`amd64`, `arm64`), and Windows (`amd64`, `arm64`) release archives via GoReleaser.
