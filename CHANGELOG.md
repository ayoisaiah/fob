# Changelog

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
