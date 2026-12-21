# What is fob?

`fob` is a cross-platform OTP authenticator for the terminal, written in Go. It stores your 2FA secrets locally in an encrypted vault and gives you two ways to work with them:

- A **pipe-friendly CLI** for scripts, automation, and quick lookups (`fob code github:work --raw`).
- A **searchable TUI** for interactive use with fuzzy filtering, pinning, privacy mode, QR code display, and in-place editing.

![fob TUI](/screenshot.png)

## Why fob?

- **Local-first and encrypted**: Secrets are stored in an AES-256-GCM encrypted vault with Argon2id key derivation (`time=3`, `memory=64 MiB`, `threads=4`).
- **Fast terminal workflow**: Copy codes with a single keystroke, auto-wait for a fresh code when the current one is about to expire (`min_validity`), and auto-clear the clipboard afterward.
- **No secret leakage in arguments**: Secrets are never accepted as positional CLI arguments; enroll via clipboard, QR code image, stdin, or masked prompts.
- **Multi-format backups**: Import from and export to `fob`, `aegis`, `2fas`, `stratum`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `otpauth`, and Google Authenticator migration (`otpauth-migration://`) backups.
- **Named vaults & optional OS keychain**: Separate work and personal accounts into distinct vaults, switch between them live in the TUI, and optionally enable OS keychain unlock.

## Scope

`fob` supports **TOTP**, **HOTP**, **Steam Guard**, and **Yandex.Key**. Cloud sync is intentionally out of scope.
