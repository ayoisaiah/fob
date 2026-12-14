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

<h1 align="center">fob - Authentificateur TOTP pour le Terminal</h1>

`fob` génère des codes 2FA TOTP dans votre terminal. Il propose à la fois une CLI adaptée aux scripts et une TUI avec recherche pour un usage interactif.

![fob TUI](../docs/screenshot.png)

## Installation

Téléchargez une archive précompilée pour Linux, macOS ou Windows (`amd64` / `arm64`) depuis [GitHub Releases](https://github.com/ayoisaiah/fob/releases), ou installez depuis les sources (Go 1.27.5+) :

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Les versions Linux incluent également des paquets Debian (`.deb`), RPM (`.rpm`), Alpine (`.apk`) et Arch Linux (`.pkg.tar.zst`) pour les deux architectures.

Pour les changements non publiés, téléchargez la [version nightly](https://github.com/ayoisaiah/fob/releases/tag/nightly). Elle est mise à jour à chaque push sur `master` et peut contenir des bugs.

## Démarrage rapide

### Enregistrer un compte

Copiez une image de QR code ou une URI `otpauth://totp/...` dans le presse-papiers et exécutez :

```sh
fob new
```

Si le presse-papiers est vide ou indisponible, `fob` bascule sur des invites masquées. Vous pouvez aussi fournir un secret via stdin :

```sh
fob new github:work < secret.txt
```

Dans `issuer:account`, l'émetteur peut contenir jusqu'à 32 caractères et le compte optionnel jusqu'à 64. Ces limites s'appliquent également aux imports, renommages et modifications.

Options : `--digits` (`6`–`8`), `--period` (secondes, `30` par défaut), `--algo` (`SHA1`, `SHA256`, `SHA512`), `--force`.

### Générer des codes

```sh
fob github                # Tableau des comptes correspondants
fob github:work --raw     # Code brut pour les scripts (correspondance exacte)
fob github:work --copy    # Copier le code dans le presse-papiers (correspondance exacte)
```

### Gérer les comptes et les coffres

```sh
fob                       # Lancer la TUI interactive
fob ls                    # Lister les comptes enregistrés
fob rm github:work        # Supprimer un compte
fob --vault work          # Utiliser un coffre nommé (créé au premier enregistrement)
fob vaults                # Lister les coffres existants
```

### Import et export

L'import et l'export prennent en charge `otpauth`, `stratum`, `aegis` (y compris chiffré avec `--encrypt`), `2fas`, `google` (`otpauth-migration://`), `bitwarden` et le JSON `fob` :

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format aegis --encrypt --output aegis-enc.json
fob export --format otpauth --yes --output accounts.txt
```

## Raccourcis TUI

| Touche | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Déplacer la sélection |
| `/` | Filtrer les comptes (`esc` efface, puis quitte la recherche) |
| `enter` / `c` | Copier le code actuel |
| `n` | Copier le code suivant |
| `p` | Épingler ou détacher le compte |
| `l` | Verrouiller le coffre immédiatement |
| `?` | Afficher/masquer l'aide complète |
| `q` / `ctrl+c` | Quitter |

Les codes copiés sont effacés du presse-papiers après `clipboard_clear` (`60s` par défaut) si `fob` est toujours actif et que le presse-papiers contient encore ce code.

## Configuration et stockage

- **Coffres :** `$XDG_DATA_HOME/fob/` (`vault.enc` pour `default`, `vault-<name>.enc` pour les coffres nommés)
- **Configuration :** `$XDG_CONFIG_HOME/fob/config.yaml`
- **Variables d'environnement :** `FOB_PASS` pour le déverrouillage non interactif et `FOB_BACKUP_PASS` pour les sauvegardes Aegis chiffrées

Exemple de `config.yaml` :

```yaml
auto_lock: 5m         # Verrouiller la TUI après inactivité (0 pour désactiver)
clipboard_clear: 60s  # Effacer les codes TOTP copiés après un délai (0 pour désactiver)
icons: true           # Afficher les icônes Nerd Font dans la TUI
```

## Sécurité

- **Chiffrement :** AES-256-GCM avec dérivation de clé Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) et un sel aléatoire de 16 octets par coffre.
- **Écritures atomiques :** Les mises à jour du coffre utilisent un verrouillage exclusif de fichier et `CreateTemp` -> `Sync` -> `Rename`.
- **Sauvegardes :** Conservez une sauvegarde de `vault.enc` (et de tout fichier `vault-<name>.enc`) ; il n'y a aucune récupération de mot de passe.
- **Portée :** TOTP uniquement (HOTP, Steam Guard et synchronisation cloud non pris en charge).

## Licence

[MIT](../LICENCE)
