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

<h1 align="center">fob - Authentificateur TOTP pour le terminal</h1>

**fob** génère des codes 2FA TOTP dans votre terminal. Il fournit à la fois une CLI adaptée aux scripts et une TUI avec recherche pour un usage interactif. Écrit en Go !

![fob TUI](../docs/screenshot.png)

## Ce que propose fob

- **Coffres locaux chiffrés** : Protège vos secrets avec AES-256-GCM et dérivation de clé Argon2id (`time=3`, `memory=64 MiB`, `threads=4`), verrouillage de fichiers et écritures atomiques.
- **CLI adaptée aux scripts** : Générez des codes bruts, copiez-les dans le presse-papiers ou produisez du JSON structuré avec des codes de sortie distincts.
- **TUI interactive** : Recherche floue, comptes épinglés, mode confidentialité, ajout/édition/suppression sur place et affichage de QR codes dans le terminal.
- **Ajout simplifié** : Ajoutez des comptes depuis une image QR du presse-papiers, un fichier image, une URI `otpauth://`, stdin ou des invites masquées.
- **Coffres nommés & trousseau** : Séparez vos comptes dans plusieurs coffres et déverrouillez-les optionnellement via le trousseau du système.
- **Sauvegardes multi-formats** : Importez et exportez des sauvegardes `fob`, `aegis`, `2fas`, `stratum`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `otpauth` et de migration Google Authenticator.

`fob` prend en charge TOTP, HOTP, Steam Guard et Yandex.Key (`yaotp`) (la synchronisation cloud n'est pas prise en charge).

## ⚡ Installation

Installez sur Linux ou macOS avec :

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Ou installez depuis les sources (nécessite Go 1.27.5+) :

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Les autres options d'installation (archives précompilées, paquets `.deb`/`.rpm`/`.apk`/`.pkg.tar.zst` et builds nightly) sont documentées dans [Premiers pas](https://fob.freshman.tech/guide/getting-started.html).

fob utilise une police [Nerd Font](https://www.nerdfonts.com) pour afficher les icônes des comptes. Si des carrés vides apparaissent à la place, installez une de ces polices ou ajoutez `icons: false` au fichier de configuration. La commande `fob config path` indique son emplacement.

## 📃 Liens rapides

- [Qu'est-ce que fob ?](https://fob.freshman.tech/guide/what-is-fob.html)
- [Premiers pas](https://fob.freshman.tech/guide/getting-started.html)
- [Ajouter des comptes](https://fob.freshman.tech/guide/enrolling-accounts.html)
- [Générer des codes](https://fob.freshman.tech/guide/generating-codes.html)
- [TUI interactive](https://fob.freshman.tech/guide/tui.html)
- [Gérer les coffres](https://fob.freshman.tech/guide/managing-vaults.html)
- [Déverrouillage par trousseau OS](https://fob.freshman.tech/guide/keychain.html)
- [Import & Export](https://fob.freshman.tech/guide/import-export.html)
- [Configuration](https://fob.freshman.tech/guide/configuration.html)
- [Modèle de sécurité](https://fob.freshman.tech/guide/security.html)
- [Options en ligne de commande](https://fob.freshman.tech/reference/cli-options.html)
- [Variables d'environnement](https://fob.freshman.tech/reference/env-variables.html)
- [Codes de sortie](https://fob.freshman.tech/reference/exit-codes.html)
- [Changelog](https://fob.freshman.tech/reference/changelog.html)

## 🤝 Contribuer

Les rapports de bugs et demandes de fonctionnalités sont les bienvenus ! Veuillez ouvrir une issue avant de créer une pull request.

## ⚖ Licence

Créé par Ayooluwa Isaiah et publié sous les termes de la [Licence MIT](../LICENCE).
