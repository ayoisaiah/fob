**Read this in other languages:** [العربية](i18n/README.ar.md) | [Deutsch](i18n/README.de.md) | [Español](i18n/README.es.md) | [Français](i18n/README.fr.md) | [Português](i18n/README.pt.md) | [Русский](i18n/README.ru.md) | [繁體中文](i18n/README.zh.md) | [Tiếng Việt](i18n/README.vi.md)

<p align="center">
   <img src="docs/fob.png" width="276" height="108" alt="fob">
</p>

<p align="center">
   <a href="https://makeapullrequest.com"><img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg?style=flat" alt="PRs welcome"></a>
   <a href="https://github.com/ayoisaiah/fob/actions/workflows/test.yml"><img src="https://github.com/ayoisaiah/fob/actions/workflows/test.yml/badge.svg" alt="GitHub Actions"></a>
   <a href="https://go.dev"><img src="https://img.shields.io/badge/Made%20with-Go-1f425f.svg" alt="made-with-Go"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/ayoisaiah/fob.svg" alt="Go.mod version"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/LICENCE"><img src="https://img.shields.io/github/license/ayoisaiah/fob.svg" alt="LICENCE"></a>
   <a href="https://github.com/ayoisaiah/fob/releases/"><img src="https://img.shields.io/github/release/ayoisaiah/fob.svg" alt="Latest release"></a>
</p>

<h1 align="center">fob - TOTP Authenticator for the Terminal</h1>

**fob** generates TOTP 2FA codes in your terminal. It provides both a pipe-friendly CLI for scripts and a searchable TUI for interactive use. Written in Go!

![fob TUI](docs/screenshot.png)

## What does fob offer?

- **Encrypted Local Vaults**: Stores secrets with AES-256-GCM and Argon2id key derivation (`time=3`, `memory=64 MiB`, `threads=4`), file locking, and atomic writes.
- **Pipe-Friendly CLI**: Generate raw codes, copy to the clipboard, or output structured JSON with distinct exit codes.
- **Interactive TUI**: Fuzzy search, pinned accounts, privacy mode, in-place add/edit/delete, and terminal QR code display.
- **Easy Enrollment**: Add accounts from clipboard QR images, image files, `otpauth://` URIs, stdin, or masked prompts.
- **Named Vaults & Keychain**: Isolate accounts across multiple vaults and optionally unlock via your OS keychain.
- **Multi-Format Backups**: Import and export `fob`, `aegis`, `2fas`, `stratum`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `otpauth`, and Google Authenticator migration backups.

`fob` supports TOTP, HOTP, Steam Guard, and Yandex.Key (`yaotp`) (cloud sync is not supported).

## ⚡ Installation

Install on Linux or macOS with:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Or install from source (requires Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Other installation options (prebuilt archives, `.deb`/`.rpm`/`.apk`/`.pkg.tar.zst` packages, and nightly builds) are documented in [Getting Started](https://fob.freshman.tech/guide/getting-started.html).

fob shows account icons using a [Nerd Font](https://www.nerdfonts.com). If you see empty boxes instead, install one or set `icons: false` in your config (`fob config path` shows where it is).

## 📃 Quick links

- [What is fob?](https://fob.freshman.tech/guide/what-is-fob.html)
- [Getting Started](https://fob.freshman.tech/guide/getting-started.html)
- [Enrolling Accounts](https://fob.freshman.tech/guide/enrolling-accounts.html)
- [Generating Codes](https://fob.freshman.tech/guide/generating-codes.html)
- [Interactive TUI](https://fob.freshman.tech/guide/tui.html)
- [Managing Vaults](https://fob.freshman.tech/guide/managing-vaults.html)
- [OS Keychain Unlock](https://fob.freshman.tech/guide/keychain.html)
- [Import & Export](https://fob.freshman.tech/guide/import-export.html)
- [Configuration](https://fob.freshman.tech/guide/configuration.html)
- [Security Model](https://fob.freshman.tech/guide/security.html)
- [Command-Line Options](https://fob.freshman.tech/reference/cli-options.html)
- [Environment Variables](https://fob.freshman.tech/reference/env-variables.html)
- [Exit Codes](https://fob.freshman.tech/reference/exit-codes.html)
- [Changelog](https://fob.freshman.tech/reference/changelog.html)

## 🤝 Contribute

Bug reports and feature requests are welcome! Please open an issue before creating a pull request.

## ⚖ Licence

Created by Ayooluwa Isaiah and released under the terms of the [MIT Licence](LICENCE).
