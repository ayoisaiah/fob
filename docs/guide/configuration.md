# Configuration

The first command that loads configuration creates `$XDG_CONFIG_HOME/fob/config.yaml` with default settings if the file is missing. This includes `fob ls`, `fob config path`, and `fob config check`. Existing files are preserved.

If permissions or a read-only filesystem prevent creation, fob warns on stderr and uses the built-in defaults. `fob config init` and `fob config edit` require a file and return an error instead. An unreadable or invalid existing file always causes an error.

## Managing `config.yaml`

```sh
fob config init    # Write a default config.yaml if it does not exist
fob config edit    # Open config.yaml in $VISUAL or $EDITOR, then validate
fob config check   # Validate config.yaml and report any errors
fob config path    # Print the resolved path to config.yaml
```

## Example `config.yaml`

```yaml
default_vault: default  # Default vault when --vault and FOB_VAULT are unset
theme: auto             # Color theme: auto, dark, or light
auto_lock: 5m           # Lock TUI after inactivity (0 to disable)
clipboard_clear: 30s    # Clear copied TOTP codes after delay (0 to disable)
min_validity: 5s        # Wait for next code if remaining validity is shorter (0 to disable)
icons: true             # Show Nerd Font issuer icons in the TUI
search_on_start: false  # Focus search when launching the TUI
privacy_mode: false     # Mask unselected or all codes in the TUI
defaults:
  digits: 6             # Default digits for new accounts (6-8)
  period: 30            # Default rotation period in seconds (> 0)
  algorithm: SHA1       # Default algorithm: SHA1, SHA256, or SHA512
```

## Settings reference

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `default_vault` | string | `default` | Vault used when `--vault` and `FOB_VAULT` are unset. |
| `theme` | string | `auto` | TUI theme: `auto`, `dark`, or `light`. |
| `auto_lock` | duration | `5m` | Inactivity duration before the TUI locks (`0` disables). |
| `clipboard_clear` | duration | `30s` | Delay before clearing a copied code from the clipboard (`0` disables). |
| `min_validity` | duration | `5s` | Wait for the next code if less than this remains (`0` disables). |
| `icons` | bool | `true` | Render Nerd Font issuer icons in the TUI. |
| `search_on_start` | bool | `false` | Focus the search bar immediately when launching the TUI. |
| `privacy_mode` | bool | `false` | Mask codes in the TUI until copied or revealed. |
| `defaults.digits` | int | `6` | Default code length (`6`, `7`, or `8`) for `fob new`. |
| `defaults.period` | int | `30` | Default period in seconds (`> 0`) for `fob new`. |
| `defaults.algorithm` | string | `SHA1` | Default hash algorithm (`SHA1`, `SHA256`, or `SHA512`) for `fob new`. |

Durations use Go duration syntax (e.g., `30s`, `5m`, `1h`). Negative durations are rejected.
