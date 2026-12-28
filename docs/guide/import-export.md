# Import & Export

`fob` can migrate accounts to and from other authenticators and produce encrypted or plaintext backups.

## Supported formats

| Format | Aliases | Encrypted Export | Export types |
| --- | --- | --- | --- |
| `fob` | — | Yes (default) | TOTP, HOTP, Steam, Yandex |
| `aegis` | — | Yes (default) | TOTP, HOTP, Steam, Yandex |
| `andotp` | — | Yes (default) | TOTP, HOTP, Steam |
| `ente` | `ente-auth` | Yes (default) | TOTP, HOTP, Steam |
| `otpauth` | `uri` | No | TOTP, HOTP, Steam, Yandex |
| `stratum` | `authenticator-pro` | Yes (default) | TOTP, HOTP, Steam, Yandex |
| `2fas` | `twofas` | No | TOTP, HOTP, Steam |
| `bitwarden` | — | No | TOTP, Steam |
| `freeotp` | `freeotp+`, `freeotp-plus` | No | TOTP, HOTP |
| `keepassxc` | `keepass` | No | TOTP, Steam |
| `google` | `otpauth-migration` | No | TOTP |

Import supports automatic format detection (`--format auto`, the default). Export defaults to `fob`.

## Importing

### From a backup file or stdin

```sh
fob import backup.fob
fob import --format aegis - < aegis-export.json
```

By default, `fob import` skips accounts whose secret is already in your vault, imports entries with the same name and a different secret under a new numbered name (`GitHub:ayo (2)` or `GitHub:2`), and leaves out invalid entries while reporting each one. Pass `--strict` to abort and import nothing if any entry would be left out or renamed.

### From QR code images

Import one or more PNG, JPEG, or GIF QR code images, including multi-part Google Authenticator `otpauth-migration://` batches:

```sh
fob import migration.png
fob import part1.png part2.jpg
```

Multiple file arguments are only supported for QR code images.

### Previewing and comparing

Validate a backup without modifying or opening your vault:

```sh
fob import --dry-run backup.json
fob import --dry-run --json backup.json
```

Compare a backup against your existing vault to see what would be added, duplicated, or skipped:

```sh
fob import --compare backup.json
fob import --compare --json backup.json
```

### Interactive selection

Choose exactly which accounts to import:

```sh
fob import --interactive backup.json
fob import -i backup.json
```

## Exporting

Exports are **encrypted by default** for `fob`, `aegis`, `andotp`, `ente`, and `stratum`. Pass `--unencrypted` to export plaintext secrets (which requires confirmation or `--yes`).

```sh
fob export --output backup.fob
fob export --format aegis --output aegis-backup.json
fob export --format otpauth --unencrypted --yes --output accounts.txt
```

Export only a subset of accounts by passing one or more queries:

```sh
fob export --output work.fob github okta:alice
```

Use `--force` to overwrite an existing output file without prompting. `fob` always refuses to overwrite a vault file.

To print plaintext secrets to an interactive terminal, pass `--allow-tty`. You still need to confirm the plaintext export or pass `--yes`. For binary encrypted exports, use `--output` or redirect stdout. `fob` never writes these exports to a terminal.

On FAT and exFAT drives, anyone with access to the drive can read the export file. Use an encrypted backup format to protect your secrets.

## Backup passwords

When importing or exporting an encrypted backup, `fob` prompts for a backup password or reads it from `FOB_BACKUP_PASS`.

## Limits & safety

- Maximum import input size: **32 MiB** per file/stream.
- Entries using an OTP type unsupported by the target format are refused on export with the account name, type, and a reminder that `fob export` accepts queries to select specific accounts.
- Aegis and Stratum exports require a 16-byte Yandex key with default OTP settings; Stratum also requires default Steam settings and a 4–16 character Yandex PIN.
- 2FAS export requires 5-character Steam codes.
- Bitwarden export is limited to TOTP and default Steam Guard (5 characters, 30 seconds), writing Steam entries as `steam://SECRET`.
- Maximum issuer and account length: **256** characters each (long names are truncated only for display).
- `--password-stdin` cannot be used when reading import data from stdin (`-`).
