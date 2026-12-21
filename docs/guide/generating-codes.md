# Generating Codes

Use `fob code <query>` to look up and generate OTP codes (TOTP, HOTP, Steam Guard, and Yandex.Key) from the command line.

## Basic usage

```sh
fob code github                # Table of all matching accounts
fob code github:work           # Exact match table
fob code github:work --raw     # Raw code only (for scripting)
fob code github:work --copy    # Copy code to clipboard
fob code github:work --next    # Generate the next rotation window's code
```

When `--raw` or `--copy` is used, the query must match a **single** account. If multiple accounts match, `fob` exits with code `3` and lists the ambiguous labels. For HOTP accounts, the counter advances only when using `--copy` or single-match `--raw`, not on plain display.

## JSON output

Pass `--json` for structured output (cannot be combined with `--raw`):

```sh
fob code github --json
```

Each entry includes `issuer`, `account`, `label`, `code`, `period`, and `remaining` (seconds left in the current window).

## Minimum validity (`--min-validity`)

When copying a code that is about to expire, `--min-validity` waits until the next rotation window before returning or copying the code.

- With `--copy` (and without `--next`), `fob` automatically defaults to the `min_validity` setting in `config.yaml` (default `5s`).
- Pass `--min-validity 10s` to override it for a single command, or `--min-validity 0` to disable waiting.

```sh
fob code github:work --copy --min-validity 10s
```

If `--min-validity` exceeds an account's rotation period, `fob` returns an error. For multiple matches, `fob` checks all codes after each wait. It returns an error if another wait would take longer than one rotation of the slowest account in total.

## Scripting examples

Copy a code directly into a command that reads from stdin:

```sh
fob code github:work --raw | some-cli --otp-stdin
```

Supply the vault password non-interactively using a file with mode `0600`, stdin, or `FOB_PASS`:

```sh
fob --password-file ~/.config/fob/pass code github:work --raw
```

```sh
cat ~/.config/fob/pass | fob --password-stdin code github:work --raw
```

```sh
FOB_PASS='...' fob code github:work --raw
```

## Listing accounts

List all stored accounts in the active vault (secrets are omitted in JSON output):

```sh
fob ls
fob ls --json
```
