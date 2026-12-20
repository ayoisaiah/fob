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

`fob` erzeugt TOTP-2FA-Codes direkt in Ihrem Terminal. Es bietet sowohl eine skriptfreundliche CLI als auch eine durchsuchbare TUI für die interaktive Nutzung.

![fob TUI](../docs/screenshot.png)

## Installation

Installieren Sie unter Linux oder macOS mit:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Oder laden Sie ein vorkompiliertes Archiv für Linux, macOS oder Windows (`amd64` / `arm64`) von [GitHub Releases](https://github.com/ayoisaiah/fob/releases) herunter oder installieren Sie aus dem Quellcode (Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Linux-Releases enthalten außerdem Debian- (`.deb`), RPM- (`.rpm`), Alpine- (`.apk`) und Arch-Linux-Pakete (`.pkg.tar.zst`) für beide Architekturen.

Für unveröffentlichte Änderungen laden Sie den [Nightly-Build](https://github.com/ayoisaiah/fob/releases/tag/nightly) herunter. Er wird bei Pushes auf `master` aktualisiert und kann Fehler enthalten.

## Schnellstart

### Konto hinzufügen

Kopieren Sie ein QR-Code-Bild oder eine `otpauth://totp/...`-URI in die Zwischenablage und führen Sie aus:

```sh
fob new
fob new qr.png            # Oder direkt ein PNG/JPEG/GIF-QR-Code-Bild übergeben
```

Ist die Zwischenablage leer oder nicht verfügbar, greift `fob` auf maskierte Eingabeaufforderungen zurück. Sie können ein Secret auch über stdin übergeben:

```sh
fob new github:work < secret.txt
```

Bei `issuer:account` darf der Issuer bis zu 32 Zeichen und der optionale Account bis zu 64 Zeichen lang sein. Diese Grenzen gelten auch für Importe, Umbenennungen und Bearbeitungen.

Flags: `--digits` (`6`–`8`), `--period` (Sekunden, Standard `30`), `--algo` (`SHA1`, `SHA256`, `SHA512`), `--force`.

### Codes generieren

```sh
fob github                # Tabelle passender Konten
fob github:work --raw     # Reiner Code für Skripte (exakter Treffer)
fob github:work --copy    # Code in Zwischenablage kopieren (exakter Treffer)
```

### Konten & Tresore verwalten

```sh
fob                       # Interaktive TUI starten (unterstützt --search, --privacy)
fob ls                    # Gespeicherte Konten auflisten (--json für strukturierte Ausgabe)
fob qr github:work        # Scanbaren QR-Code im Terminal anzeigen
fob mv github:work gh:w   # Konto ohne Neueinrichtung umbenennen
fob rm github:work        # Konto entfernen
fob --vault work          # Benannten Tresor verwenden (wird beim ersten Konto erstellt)
fob vaults                # Vorhandene Tresore auflisten (--json für strukturierte Ausgabe)
fob config init           # Standard-config.yaml schreiben
fob config edit           # config.yaml mit anschließender Validierung bearbeiten
fob config path           # Pfad zu config.yaml ausgeben
```

Shell-Vervollständigungen sind über `fob completion bash|zsh|fish|powershell` integriert.

### Mit dem OS-Schlüsselbund entsperren

Nach dem Erstellen eines Tresors können Sie das automatische Entsperren für Ihr aktuelles Betriebssystemkonto aktivieren. Andere Programme, die unter Ihrem Konto laufen, können den gespeicherten Schlüssel möglicherweise lesen, solange Ihre Sitzung entsperrt ist.

```sh
fob keychain enable
fob keychain status
fob keychain disable
fob --password ls         # Schlüsselbund für einen Befehl umgehen
fob passwd                # Tresor-Passwort ändern
```

Verwenden Sie `fob --vault work keychain enable` für einen benannten Tresor. Zum Deaktivieren geben Sie Ihr aktuelles Tresor-Passwort bei der Aufforderung ein oder übergeben es über `FOB_PASS`. Linux benötigt `secret-tool` und einen laufenden Secret Service.

### Import & Export

Import und Export unterstützen `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration`), `bitwarden` und `fob`-JSON. Exporte sind für `fob` und `aegis` standardmäßig verschlüsselt; verwenden Sie `--unencrypted` für Klartextausgabe.

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import part1.png part2.jpg   # Google-Migrations-QR-Screenshots importieren (PNG/JPEG/GIF)
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format otpauth --unencrypted --yes --output accounts.txt
```

## TUI-Tastenkürzel

| Taste | Aktion |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Auswahl bewegen |
| `gg` / `home`, `G` / `end` | Zum Anfang / Ende springen |
| `/` | Konten filtern (`esc` leert, dann beendet Suche) |
| `enter` / `c` | Aktuellen Code kopieren |
| `y` | Aktuellen Code kopieren und beenden |
| `n` | Nächsten Code kopieren |
| `p` | Konto anheften oder lösen |
| `J` / `K` | Angeheftete Konten neu ordnen (`1`–`9` kopieren angeheftete) |
| `e` | Konto bearbeiten |
| `Q` | QR-Code anzeigen |
| `v` | Tresor wechseln (wenn mehrere Tresore existieren) |
| `h` | Datenschutzmodus umschalten |
| `l` | Tresor sofort sperren |
| `?` | Vollständige Hilfe umschalten |
| `q` / `ctrl+c` | Beenden |

Kopierte Codes werden nach `clipboard_clear` (Standard `30s`) aus der Zwischenablage entfernt, sofern `fob` noch läuft und die Zwischenablage noch denselben Code enthält.

## Konfiguration & Speicherung

- **Tresore:** `$XDG_DATA_HOME/fob/` (`vault.enc` für `default`, `vault-<name>.enc` für benannte Tresore)
- **Konfiguration:** `$XDG_CONFIG_HOME/fob/config.yaml` (explizit über `fob config init` erstellt)
- **Tresorauswahl:** `--vault` > `FOB_VAULT` > `default_vault` > `default`
- **Umgebungsvariablen:** `FOB_VAULT`, `FOB_PASS` (hat Vorrang vor dem Schlüsselbund), `FOB_NEW_PASS`, `FOB_BACKUP_PASS`

Beispiel `config.yaml`:

```yaml
default_vault: default  # Standard-Tresor, wenn --vault und FOB_VAULT nicht gesetzt sind
auto_lock: 5m           # TUI nach Inaktivität sperren (0 zum Deaktivieren)
clipboard_clear: 30s    # Kopierte TOTP-Codes nach Verzögerung löschen (0 zum Deaktivieren)
min_validity: 5s        # Auf nächsten Code warten, wenn Restgültigkeit kürzer ist
icons: true             # Nerd-Font-Issuer-Symbole in der TUI anzeigen
search_on_start: false  # Suche beim Start der TUI fokussieren
privacy_mode: false     # Nicht ausgewählte oder alle Codes in der TUI verbergen
```

## Sicherheit

- **Verschlüsselung:** AES-256-GCM mit Argon2id-Schlüsselableitung (`time=3`, `memory=64 MiB`, `threads=4`) und zufälligem 16-Byte-Salt pro Tresor.
- **Atomare Schreibvorgänge:** Tresor-Updates nutzen eine exklusive Dateisperre und atomares `CreateTemp` -> `Sync` -> `Rename`.
- **Backups:** Sichern Sie `vault.enc` (und alle `vault-<name>.enc`-Dateien); es gibt keine Passwortwiederherstellung.
- **Umfang:** Nur TOTP (HOTP, Steam Guard und Cloud-Sync werden nicht unterstützt).

## Lizenz

[MIT](../LICENCE)
