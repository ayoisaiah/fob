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

Installez sur Linux ou macOS avec :

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Ou téléchargez une archive précompilée pour Linux, macOS ou Windows (`amd64` / `arm64`) depuis [GitHub Releases](https://github.com/ayoisaiah/fob/releases), ou installez depuis les sources (Go 1.27.5+) :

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
fob new qr.png            # Ou passez directement une image QR PNG/JPEG/GIF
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
fob                       # Lancer la TUI interactive (accepte --search, --privacy)
fob ls                    # Lister les comptes enregistrés (--json pour une sortie structurée)
fob qr github:work        # Afficher un QR code scannable dans le terminal
fob mv github:work gh:w   # Renommer un compte sans le réenregistrer
fob rm github:work        # Supprimer un compte
fob --vault work          # Utiliser un coffre nommé (créé au premier enregistrement)
fob vaults                # Lister les coffres existants (--json pour une sortie structurée)
fob config init           # Écrire un config.yaml par défaut
fob config edit           # Modifier config.yaml avec validation après édition
fob config path           # Afficher le chemin de config.yaml
```

La complétion shell est intégrée via `fob completion bash|zsh|fish|powershell`.

### Déverrouiller avec le trousseau du système

Après avoir créé un coffre, vous pouvez activer le déverrouillage automatique pour votre compte système actuel. D'autres programmes exécutés sous votre compte peuvent lire la clé stockée tant que votre session est déverrouillée.

```sh
fob keychain enable
fob keychain status
fob keychain disable
fob --password ls         # Ignorer le trousseau pour une commande
fob passwd                # Changer le mot de passe du coffre
```

Utilisez `fob --vault work keychain enable` pour un coffre nommé. Pour désactiver le déverrouillage automatique, saisissez le mot de passe actuel du coffre ou fournissez-le via `FOB_PASS`. Linux nécessite `secret-tool` et un Secret Service actif.

### Import et export

L'import et l'export prennent en charge `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration`), `bitwarden` et le JSON `fob`. Les exports sont chiffrés par défaut pour `fob` et `aegis` ; utilisez `--unencrypted` pour obtenir du texte en clair.

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import part1.png part2.jpg   # Importer des captures QR de migration Google (PNG/JPEG/GIF)
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format otpauth --unencrypted --yes --output accounts.txt
```

## Raccourcis TUI

| Touche | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Déplacer la sélection |
| `gg` / `home`, `G` / `end` | Aller au début / à la fin |
| `/` | Filtrer les comptes (`esc` efface, puis quitte la recherche) |
| `enter` / `c` | Copier le code actuel |
| `y` | Copier le code actuel et quitter |
| `n` | Copier le code suivant |
| `p` | Épingler ou détacher le compte |
| `J` / `K` | Réordonner les comptes épinglés (`1`–`9` copient les épinglés) |
| `e` | Modifier le compte |
| `Q` | Afficher le QR code |
| `v` | Changer de coffre (si plusieurs coffres existent) |
| `h` | Basculer le mode confidentialité |
| `l` | Verrouiller le coffre immédiatement |
| `?` | Afficher/masquer l'aide complète |
| `q` / `ctrl+c` | Quitter |

Les codes copiés sont effacés du presse-papiers après `clipboard_clear` (`30s` par défaut) si `fob` est toujours actif et que le presse-papiers contient encore ce code.

## Configuration et stockage

- **Coffres :** `$XDG_DATA_HOME/fob/` (`vault.enc` pour `default`, `vault-<name>.enc` pour les coffres nommés)
- **Configuration :** `$XDG_CONFIG_HOME/fob/config.yaml` (créé explicitement via `fob config init`)
- **Sélection du coffre :** `--vault` > `FOB_VAULT` > `default_vault` > `default`
- **Variables d'environnement :** `FOB_VAULT`, `FOB_PASS` (prioritaire sur le trousseau), `FOB_NEW_PASS`, `FOB_BACKUP_PASS`

Exemple de `config.yaml` :

```yaml
default_vault: default  # Coffre par défaut quand --vault et FOB_VAULT ne sont pas définis
auto_lock: 5m           # Verrouiller la TUI après inactivité (0 pour désactiver)
clipboard_clear: 30s    # Effacer les codes TOTP copiés après un délai (0 pour désactiver)
min_validity: 5s        # Attendre le code suivant si la validité restante est inférieure
icons: true             # Afficher les icônes Nerd Font dans la TUI
search_on_start: false  # Activer la recherche au lancement de la TUI
privacy_mode: false     # Masquer les codes non sélectionnés ou tous les codes dans la TUI
```

## Sécurité

- **Chiffrement :** AES-256-GCM avec dérivation de clé Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) et un sel aléatoire de 16 octets par coffre.
- **Écritures atomiques :** Les mises à jour du coffre utilisent un verrouillage exclusif de fichier et `CreateTemp` -> `Sync` -> `Rename`.
- **Sauvegardes :** Conservez une sauvegarde de `vault.enc` (et de tout fichier `vault-<name>.enc`) ; il n'y a aucune récupération de mot de passe.
- **Portée :** TOTP uniquement (HOTP, Steam Guard et synchronisation cloud non pris en charge).

## Licence

[MIT](../LICENCE)
