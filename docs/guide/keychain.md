# OS Keychain Unlock

After creating a vault, you can optionally store a key-wrapping credential in your operating system's keychain so `fob` can unlock the vault automatically without prompting for your master password on every run.

::: warning
Any program running as your OS user account may be able to read the stored keychain key while your session is unlocked.
:::

## Platform requirements

- **macOS**: Uses the macOS Keychain via `/usr/bin/security`. Because the item ACL trusts `security` itself, any process running as the same OS user can read the stored key without a prompt.
- **Windows**: Uses Windows Credential Manager.
- **Linux**: Requires `secret-tool` and a running Secret Service (e.g., GNOME Keyring or KWallet).

## Enabling, checking, and disabling

```sh
fob vault keychain enable
fob vault keychain status
fob vault keychain status --json
fob vault keychain disable
```

For a named vault, pass `--vault`:

```sh
fob --vault work vault keychain enable
fob --vault work vault keychain status
fob --vault work vault keychain disable
```

Disabling keychain unlock requires your current master password (prompted interactively or provided via `--password-file`, `--password-stdin`, or `FOB_PASS`).

For a lost or compromised machine, run `fob vault passwd` instead. `fob vault keychain disable` only removes the current machine's credential and does not change the vault's data encryption key, whereas `fob vault passwd` rotates the data key and removes all other keychain slots.

## Bypassing the keychain

To ignore the keychain and force a master password prompt for a single command:

```sh
fob --password ls
fob --password code github:work --raw
```

When `FOB_PASS` is set in the CLI, `fob` uses it instead of the keychain and will **not** silently fall back to the keychain if `FOB_PASS` is wrong.
