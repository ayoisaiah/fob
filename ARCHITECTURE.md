# Architecture

`fob` is a Go authenticator with a command-line interface and an interactive
terminal UI. Both use the same account model and encrypted local vaults.

```text
cmd/fob → app → internal/*
```

[`cmd/fob`](cmd/fob/main.go) handles interrupts, runs the root command, and
delegates fatal errors to `app`. Only [`app`](app/) depends on urfave/cli and
Bubble Tea. Packages under `internal/` never import `app`.

## Where to make changes

| Area | Start here |
| --- | --- |
| CLI | [app/app.go](app/app.go) registers commands. Each command has its own handler. [report.go](app/report.go) formats output and maps errors to exit codes. |
| Unlocking | [app/unlock.go](app/unlock.go) coordinates password sources, keychain access, and locking on exit. |
| Terminal UI | [app/tui.go](app/tui.go) handles screen transitions. The session tracks clipboard cleanup across locks and vault switches. |
| OTP accounts | [account](internal/account/) validates entries and selects the algorithm. [otp](internal/otp/) calculates and formats codes. |
| Enrollment and backups | [otpauth](internal/otpauth/) handles enrollment URIs and QR images. [backup](internal/backup/) detects, validates, imports, and exports backup formats. |
| Vaults | [vault](internal/vault/) owns account changes, HOTP counters, keychain access, and persistence. [config](internal/config/) resolves settings and vault paths. |
| Shared utilities | [apperr](internal/apperr/) provides errors that work with `errors.Is`. [localize](internal/localize/) loads translations. [winacl](internal/winacl/) restricts Windows file access. |

## How vaults stay consistent

[`Vault.update`](internal/vault/store.go) applies changes to a copy and commits
them to memory only after saving succeeds. While holding the file lock, the
writer checks the on-disk SHA-256 digest against the revision it loaded. If
another process changed the vault, the save returns `ErrVaultChanged`.
Otherwise, it syncs a temporary file and renames it over the vault.

## How secrets are protected

Local vaults and encrypted `fob` backups share the [vaultfile](internal/vaultfile/)
format and [cryptox](internal/cryptox/) helpers. This lets `backup` read and
write encrypted files without depending on a live `vault`.

- The v3 format encrypts the payload with a random AES-256-GCM key and
  authenticates the header. One Argon2id password slot and optional keychain
  slots each wrap the same key.
- `Vault.Lock` clears the data encryption key and removes the loaded accounts.
- Never include secrets, passwords, raw enrollment URIs, or backup contents in
  errors. Check third-party decoder errors before wrapping them.

See the [README](README.md) for usage and [AGENTS.md](AGENTS.md) for
development and testing commands.
