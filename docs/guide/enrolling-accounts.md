# Enrolling Accounts

Use `fob new` (alias `add`) to add an authenticator (TOTP, HOTP, Steam Guard, or Yandex.Key) to your vault. If the vault does not exist yet, `fob new` creates it and prompts you for a master password.

## From clipboard

Copy a QR code image or an `otpauth://totp/...` URI to your clipboard and run:

```sh
fob new
```

`fob` parses the entry, displays the account details, and asks for confirmation before saving. Pass `--yes` (`-y`) to skip confirmation in scripts.

## From a QR code image file

Pass a PNG, JPEG, or GIF image containing a QR code directly:

```sh
fob new --qr qr.png
fob new --yes --qr qr.png
```

## From stdin

Pipe a Base32 secret via stdin so it never appears in your shell history or process list:

```sh
fob new github:work < secret.txt
```

```sh
echo JBSWY3DPEHPK3PXP | fob new github:work
```

::: warning
Passing secrets as positional command arguments is intentionally disallowed. Always use stdin, a QR image, the clipboard, or interactive prompts.
:::

## Interactive prompts

If the clipboard is empty or unavailable and no secret is piped on stdin, `fob new` falls back to interactive prompts with masked secret entry.

You can also add accounts directly inside the TUI by pressing `a`.

## Label format & limits

Labels follow the `issuer:account` format (the `:account` part is optional):

- `issuer`: up to **32** Unicode characters
- `account`: up to **64** Unicode characters

These limits apply to enrollment, imports, renames, and edits.

## Options

| Flag | Short | Description |
| --- | --- | --- |
| `--type` | `-t` | OTP type: `totp`, `hotp`, `steam`, or `yandex` (default: `totp`) |
| `--algo` | `-a` | Hashing algorithm: `SHA1`, `SHA256`, or `SHA512` (default from config: `SHA1`) |
| `--digits` | `-d` | Number of digits: `6`, `7`, or `8`; `5` for `steam` (default from config: `6`) |
| `--period` | `-p` | Rotation period in seconds (default from config: `30`) |
| `--counter` | | Initial counter value for HOTP authenticators |
| `--pin` | | PIN for Yandex authenticators |
| `--force` | | Overwrite an existing authenticator with the same label |
| `--yes` | `-y` | Skip interactive confirmation when importing from clipboard or image |

Example with custom parameters:

```sh
fob new --digits 8 --period 60 --algo SHA256 acme:alice < secret.txt
```

## Updating or removing accounts

Change an account's OTP settings:

```sh
fob edit github:work --digits 8 --yes
```

Rename an account without re-enrolling it:

```sh
fob mv github:work gh:w
```

Remove an account:

```sh
fob rm github:work
fob rm --yes github:work
```

Display a scannable QR code for an account (uses the alternate screen so the secret does not remain in terminal scrollback):

```sh
fob qr github:work
```

`fob qr` refuses to write to non-terminal output unless you pass `--allow-non-tty`.
