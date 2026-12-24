# Getting Started

## Installation

### Install script (Linux & macOS)

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

### Prebuilt binaries & packages

Download a prebuilt archive for Linux, macOS, or Windows (`amd64` / `arm64`) from [GitHub Releases](https://github.com/ayoisaiah/fob/releases).

Linux releases also include:

- Debian (`.deb`)
- RPM (`.rpm`)
- Alpine (`.apk`)
- Arch Linux (`.pkg.tar.zst`)

### Go install

Requires Go 1.27.5 or later:

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

### Nightly builds

For unreleased changes, download the [nightly build](https://github.com/ayoisaiah/fob/releases/tag/nightly). It updates on pushes to `master` and may contain bugs.

## Quick Tour

### 1. Enroll your first account

Copy a QR code image or `otpauth://totp/...` URI to your clipboard and run:

```sh
fob new
```

If the clipboard is empty or unavailable, `fob` prompts you interactively with masked input for the secret. You will also be asked to create a master password for your new vault.

### 2. Launch the TUI

```sh
fob
```

Navigate with `↑`/`↓` or `j`/`k`, filter with `/`, press `enter` or `c` to copy the current code, and `q` to quit.

fob shows account icons using a [Nerd Font](https://www.nerdfonts.com). If you see empty boxes instead, install one or set `icons: false` in your config (`fob config path` shows where it is).

### 3. Generate a code from the CLI

```sh
fob code github                # Table of matching accounts
fob code github:work --raw     # Raw code for scripting (exact match required)
fob code github:work --copy    # Copy code to clipboard (exact match required)
```

### 4. List accounts

```sh
fob ls
fob ls --json
```

### 5. Shell completions

Built-in shell completions are available for Bash, Zsh, Fish, and PowerShell:

```sh
fob completion bash
fob completion zsh
fob completion fish
fob completion powershell
```
