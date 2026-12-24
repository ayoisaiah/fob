# Interactive TUI

Run `fob` with no subcommand to launch the interactive terminal UI.

![fob TUI](/screenshot.png)

## Startup flags

```sh
fob --search     # Focus search immediately (short: -s)
fob --privacy    # Mask codes until copied or revealed
fob --vault work # Open a specific named vault
```

You can also enable `search_on_start` and `privacy_mode` permanently in [`config.yaml`](/guide/configuration).

## Keybindings

### Navigation & search

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move selection |
| `gg` / `home` | Jump to top |
| `G` / `end` | Jump to bottom |
| `/` | Filter accounts (full-label, multi-word, and fuzzy matching) |
| `esc` | Clear search filter, then exit search |

### Copying codes

| Key | Action |
| --- | --- |
| `enter` / `c` | Copy current code |
| `y` | Copy current code and quit |
| `n` | Copy next code |
| `1`–`9` | Copy pinned account by position |

Copied codes are automatically cleared from the clipboard after `clipboard_clear` (default `30s`) if the clipboard still holds that code. On exit, `fob` schedules the remaining delay. If scheduling fails, it warns you and leaves the clipboard unchanged.

If the remaining validity is shorter than `min_validity` (default `5s`), `fob` waits for the next code window before copying. Selecting and copying another account cancels any pending wait.

### Managing accounts

| Key | Action |
| --- | --- |
| `p` | Pin or unpin selected account |
| `J` / `shift+down` | Move pinned account down |
| `K` / `shift+up` | Move pinned account up |
| `a` | Add a new account |
| `e` | Edit selected account |
| `d` | Delete selected account |
| `Q` | Display a scannable QR code |

### Vault & view

| Key | Action |
| --- | --- |
| `v` | Switch vault (shown when multiple vaults exist) |
| `h` | Toggle privacy mode |
| `l` | Lock vault immediately |
| `?` | Toggle full help |
| `q` / `esc` / `ctrl+c` | Quit |

Switching vaults with `v` locks the previous vault and clears its secrets from memory.

## Themes & icons

- `theme` in `config.yaml` accepts `auto` (default), `dark`, or `light`. In `auto` mode, `fob` detects your terminal background.
- `icons: true` (default) displays Nerd Font issuer icons. Set `icons: false` if you do not use a Nerd Font.
