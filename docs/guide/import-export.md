# Import & Export

`fob` can migrate accounts to and from other authenticators and produce encrypted or plaintext backups.

## Supported formats

| Format | Aliases | Encrypted Export |
| --- | --- | --- |
| `fob` | — | Yes (default) |
| `aegis` | — | Yes (default) |
| `andotp` | — | Yes (default) |
| `ente` | `ente-auth` | Yes (default) |
| `otpauth` | `uri` | No |
| `stratum` | `authenticator-pro` | No |
| `2fas` | `twofas` | No |
| `bitwarden` | — | No |
| `freeotp` | `freeotp+`, `freeotp-plus` | No |
| `keepassxc` | `keepass` | No |
| `google` | `otpauth-migration` | No |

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

Exports are **encrypted by default** for `fob`, `aegis`, `andotp`, and `ente`. Pass `--unencrypted` to export plaintext secrets (which requires confirmation or `--yes`).

```sh
fob export --output backup.fob
fob export --format aegis --output aegis-backup.json
fob export --format otpauth --unencrypted --yes --output accounts.txt
```

Export only a subset of accounts by passing one or more queries:

```sh
fob export --output work.fob github okta:alice
```

Use `--force` to allow overwriting an existing output file. `fob` refuses to write an export directly onto a vault file, and refuses to write binary encrypted `fob` exports or plaintext exports directly to an interactive terminal (use `--output`, redirect stdout, or pass `--force` for plaintext).

On FAT and exFAT drives, anyone with access to the drive can read the export file. Use an encrypted backup format to protect your secrets.

## Backup passwords

When importing or exporting an encrypted backup, `fob` prompts for a backup password or reads it from `FOB_BACKUP_PASS`.

## Limits & safety

- Maximum import input size: **32 MiB** per file/stream.
- Entries using an OTP type unsupported by the target format are refused on export with the account name, type, and a reminder that `fob export` accepts queries to select specific accounts.
- Bitwarden export is limited to TOTP and default Steam Guard (5 characters, 30 seconds), writing Steam entries as `steam://SECRET`.
- Maximum issuer and account length: **256** characters each (long names are truncated only for display).
- `--password-stdin` cannot be used when reading import data from stdin (`-`).
