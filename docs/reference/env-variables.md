# Environment Variables

| Variable | Purpose |
| --- | --- |
| `FOB_VAULT` | Select the vault to use when `--vault` is not passed. Overrides `default_vault` in `config.yaml`. |
| `FOB_PASS` | Master password for unlocking the active vault. Takes precedence over the OS keychain. |
| `FOB_NEW_PASS` | New master password for non-interactive `fob vault passwd`. |
| `FOB_BACKUP_PASS` | Password for encrypting or decrypting `fob`, `aegis`, `andotp`, and `ente` backups. |
| `VISUAL` / `EDITOR` | Editor launched by `fob config edit` (`VISUAL` takes precedence over `EDITOR`). |
| `XDG_DATA_HOME` | Base directory for vault storage (`$XDG_DATA_HOME/fob/`). |
| `XDG_CONFIG_HOME` | Base directory for configuration (`$XDG_CONFIG_HOME/fob/config.yaml`). |

## Security note

`fob` strips `FOB_PASS`, `FOB_NEW_PASS`, and `FOB_BACKUP_PASS` from the environment of child processes such as editors and clipboard helpers.
