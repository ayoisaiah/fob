# Managing Vaults

`fob` supports multiple independent encrypted vaults so you can isolate accounts (for example, separating personal and work secrets with different passwords).

## Storage locations

By default, vaults live in `$XDG_DATA_HOME/fob/`:

- `default` vault: `vault.enc`
- Named vault `<name>`: `vault-<name>.enc`

On systems where `XDG_DATA_HOME` is unset, standard OS data directories are used (via [`xdg`](https://github.com/adrg/xdg)).

## Vault selection precedence

`fob` selects the active vault in the following order:

1. `--vault <name>` flag
2. `FOB_VAULT` environment variable
3. `default_vault` in `config.yaml`
4. `default`

## Creating and using a named vault

Named vaults are created automatically on first enrollment:

```sh
fob --vault work new
fob --vault work ls
fob --vault work code okta --copy
fob --vault work
```

## Listing vaults

```sh
fob vault ls
fob vault ls --json
```

Inside the TUI, press `v` to switch between vaults whenever more than one vault exists.

## Moving accounts between vaults

Use `fob mv` with `--to-vault` to move accounts across vaults:

```sh
fob mv github:work --to-vault work
```

If you omit the account query, `fob mv --to-vault work` opens an interactive selector so you can move multiple accounts at once:

```sh
fob mv --to-vault work
```

`fob` verifies source vault freshness and saves the batch to the destination vault before removing it from the source vault. If saving to the destination fails, the source vault is left untouched.

## Changing a vault password

```sh
fob vault passwd
fob --vault work vault passwd
```

For non-interactive use, supply the current password (via `--password-file`, `--password-stdin`, or `FOB_PASS`) and the new password via `FOB_NEW_PASS`.

Changing the password generates a new data encryption key, re-encrypts the vault with it, and removes keychain unlock slots for all other machines. If this machine has keychain unlock enabled, its credential is replaced so automatic unlock continues working here; other machines must run `fob vault keychain enable` again.

::: warning
Old copies of the vault file still open with the old password. If a copy may have been stolen, change the vault password and set up 2FA again on the affected accounts.
:::
