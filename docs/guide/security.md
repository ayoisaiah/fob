# Security Model

## Vault encryption

`fob` uses vault format **v3**:

- **Cipher**: AES-256-GCM with a random 32-byte data encryption key (DEK).
- **Key derivation**: Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) with a random 16-byte salt per vault.
- **Key wrapping**: The DEK is wrapped in unlock slots (one password slot, plus optional OS keychain slots). Slot metadata is authenticated with GCM additional authenticated data (AAD) bound to the vault file ID, slot ID, and slot type.
- **Strict validation**: Vaults with more than one password slot or out-of-range KDF parameters are rejected as corrupt.

::: warning
Keep backups of `vault.enc` (and any `vault-<name>.enc` files). There is no password recovery if you lose your master password and have no backup.
:::

## Atomic writes & file locking

Every vault update acquires an exclusive lock file (`<vault>.lock`) and writes changes using `CreateTemp` → `Sync` → `Rename`.

- Before replacing the vault file, `fob` checks the on-disk revision so stale processes cannot silently overwrite concurrent edits.
- On Windows, vault locks are released automatically if a process exits or crashes.

## Secret handling

- **No secrets in CLI arguments**: `fob new` rejects secrets passed as positional arguments.
- **Alternate screen for QR codes**: `fob qr` and the TUI QR viewer (`Q`) use the alternate screen so secrets are not left in terminal scrollback. `fob qr` refuses non-terminal output unless `--allow-non-tty` is passed.
- **Password file permissions**: `--password-file` requires mode `0600` on Unix.
- **Child process hygiene**: Password environment variables (`FOB_PASS`, `FOB_NEW_PASS`, `FOB_BACKUP_PASS`) are stripped from child processes such as editors (`fob config edit`) and clipboard helpers.
- **Error redaction**: Error messages intentionally omit secrets, raw `otpauth://` URIs, and backup payloads.
- **Clipboard auto-clear**: Copied codes are cleared after `clipboard_clear` (default `30s`) if the clipboard still contains that code. On exit, `fob` schedules the remaining delay. If scheduling fails, it warns you and leaves the clipboard unchanged.
- **Memory clearing**: Switching vaults or locking the TUI clears decrypted vault state in memory (best-effort; Go strings and parser buffers may persist until GC).

## Changing your password

`fob vault passwd` generates a new data encryption key (DEK), re-encrypts the vault with it, replaces this machine's keychain credential (if enabled), and removes all other keychain slots. Neither the old password nor any earlier keychain credential can open newer versions of the vault.

**What a password change cannot do:** old copies of the vault file (such as backups or synced copies) still open with the old password. For a lost machine or if a copy may have been stolen, change the vault password on a trusted machine to rotate the DEK and revoke other keychain slots, and set up 2FA again on the affected accounts.

## OS keychain trade-offs

Enabling `fob vault keychain enable` improves convenience by storing a key-wrapping credential in your OS keychain, but **any process running as your OS user** may be able to read that key while your session is unlocked. Use `--password` to bypass the keychain for a single command.
