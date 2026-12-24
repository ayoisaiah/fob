<p align="center">
   <img src="../docs/fob.png" width="276" height="108" alt="fob">
</p>

<p align="center">
   <a href="https://makeapullrequest.com"><img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg?style=flat" alt="PRs welcome"></a>
   <a href="https://github.com/ayoisaiah/fob/actions/workflows/test.yml"><img src="https://github.com/ayoisaiah/fob/actions/workflows/test.yml/badge.svg" alt="GitHub Actions"></a>
   <a href="https://go.dev"><img src="https://img.shields.io/badge/Made%20with-Go-1f425f.svg" alt="made-with-Go"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/ayoisaiah/fob.svg" alt="Go.mod version"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/LICENCE"><img src="https://img.shields.io/github/license/ayoisaiah/fob.svg" alt="LICENCE"></a>
   <a href="https://github.com/ayoisaiah/fob/releases/"><img src="https://img.shields.io/github/release/ayoisaiah/fob.svg" alt="Latest release"></a>
</p>

<h1 align="center">fob - TOTP-Authenticator für das Terminal</h1>

**fob** erzeugt TOTP-2FA-Codes direkt in Ihrem Terminal. Es bietet sowohl eine skriptfreundliche CLI als auch eine durchsuchbare TUI für die interaktive Nutzung. Geschrieben in Go!

![fob TUI](../docs/screenshot.png)

## Was bietet fob?

- **Verschlüsselte lokale Tresore**: Speichert Geheimnisse mit AES-256-GCM und Argon2id-Schlüsselableitung (`time=3`, `memory=64 MiB`, `threads=4`), Dateisperren und atomaren Schreibvorgängen.
- **Skriptfreundliche CLI**: Erzeugt rohe Codes, kopiert sie in die Zwischenablage oder gibt strukturiertes JSON mit eindeutigen Exit-Codes aus.
- **Interaktive TUI**: Fuzzy-Suche, angeheftete Konten, Datenschutzmodus, direktes Hinzufügen/Bearbeiten/Löschen und QR-Code-Anzeige im Terminal.
- **Einfaches Hinzufügen**: Konten über QR-Bilder in der Zwischenablage, Bilddateien, `otpauth://`-URIs, stdin oder maskierte Eingaben hinzufügen.
- **Benannte Tresore & Schlüsselbund**: Konten auf mehrere Tresore aufteilen und optional über den OS-Schlüsselbund entsperren.
- **Multi-Format-Backups**: Import und Export von `fob`, `aegis`, `2fas`, `stratum`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `otpauth` und Google-Authenticator-Migrations-Backups.

`fob` unterstützt TOTP, HOTP, Steam Guard und Yandex.Key (`yaotp`) (Cloud-Sync wird nicht unterstützt).

## ⚡ Installation

Installation unter Linux oder macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Oder aus dem Quellcode installieren (erfordert Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Weitere Installationsoptionen (vorkompilierte Archive, `.deb`/`.rpm`/`.apk`/`.pkg.tar.zst`-Pakete und Nightly-Builds) sind in [Erste Schritte](https://fob.freshman.tech/guide/getting-started.html) dokumentiert.

fob verwendet einen [Nerd Font](https://www.nerdfonts.com) für die Kontosymbole. Wenn du stattdessen leere Kästchen siehst, installiere einen solchen Font oder setze `icons: false` in deiner Konfigurationsdatei. Mit `fob config path` findest du die Datei.

## 📃 Schnelllinks

- [Was ist fob?](https://fob.freshman.tech/guide/what-is-fob.html)
- [Erste Schritte](https://fob.freshman.tech/guide/getting-started.html)
- [Konten hinzufügen](https://fob.freshman.tech/guide/enrolling-accounts.html)
- [Codes erzeugen](https://fob.freshman.tech/guide/generating-codes.html)
- [Interaktive TUI](https://fob.freshman.tech/guide/tui.html)
- [Tresore verwalten](https://fob.freshman.tech/guide/managing-vaults.html)
- [OS-Schlüsselbund-Entsperrung](https://fob.freshman.tech/guide/keychain.html)
- [Import & Export](https://fob.freshman.tech/guide/import-export.html)
- [Konfiguration](https://fob.freshman.tech/guide/configuration.html)
- [Sicherheitsmodell](https://fob.freshman.tech/guide/security.html)
- [CLI-Optionen](https://fob.freshman.tech/reference/cli-options.html)
- [Umgebungsvariablen](https://fob.freshman.tech/reference/env-variables.html)
- [Exit-Codes](https://fob.freshman.tech/reference/exit-codes.html)
- [Changelog](https://fob.freshman.tech/reference/changelog.html)

## 🤝 Mitwirken

Fehlerberichte und Feature-Wünsche sind willkommen! Bitte öffnen Sie ein Issue, bevor Sie einen Pull Request erstellen.

## ⚖ Lizenz

Erstellt von Ayooluwa Isaiah und veröffentlicht unter den Bedingungen der [MIT-Lizenz](../LICENCE).
