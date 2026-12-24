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

<h1 align="center">fob - Autenticador TOTP para o Terminal</h1>

**fob** gera códigos 2FA TOTP no seu terminal. Ele oferece tanto uma CLI amigável para scripts quanto uma TUI pesquisável para uso interativo. Escrito em Go!

![fob TUI](../docs/screenshot.png)

## O que o fob oferece?

- **Cofres locais criptografados**: Armazena segredos com AES-256-GCM e derivação de chaves Argon2id (`time=3`, `memory=64 MiB`, `threads=4`), bloqueio de arquivo e gravações atômicas.
- **CLI amigável para scripts**: Gere códigos puros, copie para a área de transferência ou emita JSON estruturado com códigos de saída distintos.
- **TUI interativa**: Busca difusa, contas fixadas, modo de privacidade, adição/edição/exclusão no local e exibição de QR code no terminal.
- **Cadastro fácil**: Adicione contas a partir de imagens QR na área de transferência, arquivos de imagem, URIs `otpauth://`, stdin ou prompts mascarados.
- **Cofres nomeados e chaveiro**: Isole contas em múltiplos cofres e desbloqueie opcionalmente pelo chaveiro do sistema operacional.
- **Backups multiformato**: Importe e exporte backups `fob`, `aegis`, `2fas`, `stratum`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `otpauth` e migração do Google Authenticator.

`fob` suporta TOTP, HOTP, Steam Guard e Yandex.Key (`yaotp`) (sincronização na nuvem não é suportada).

## ⚡ Instalação

Instale no Linux ou macOS com:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Ou instale a partir do código-fonte (requer Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Outras opções de instalação (arquivos pré-compilados, pacotes `.deb`/`.rpm`/`.apk`/`.pkg.tar.zst` e builds nightly) estão documentadas em [Primeiros passos](https://fob.freshman.tech/guide/getting-started.html).

O fob usa uma fonte [Nerd Font](https://www.nerdfonts.com) para exibir os ícones das contas. Se aparecerem quadrados vazios, instale uma dessas fontes ou adicione `icons: false` ao arquivo de configuração. O comando `fob config path` mostra onde ele fica.

## 📃 Links rápidos

- [O que é o fob?](https://fob.freshman.tech/guide/what-is-fob.html)
- [Primeiros passos](https://fob.freshman.tech/guide/getting-started.html)
- [Cadastrando contas](https://fob.freshman.tech/guide/enrolling-accounts.html)
- [Gerando códigos](https://fob.freshman.tech/guide/generating-codes.html)
- [TUI interativa](https://fob.freshman.tech/guide/tui.html)
- [Gerenciando cofres](https://fob.freshman.tech/guide/managing-vaults.html)
- [Desbloqueio pelo chaveiro do SO](https://fob.freshman.tech/guide/keychain.html)
- [Importar e exportar](https://fob.freshman.tech/guide/import-export.html)
- [Configuração](https://fob.freshman.tech/guide/configuration.html)
- [Modelo de segurança](https://fob.freshman.tech/guide/security.html)
- [Opções de linha de comando](https://fob.freshman.tech/reference/cli-options.html)
- [Variáveis de ambiente](https://fob.freshman.tech/reference/env-variables.html)
- [Códigos de saída](https://fob.freshman.tech/reference/exit-codes.html)
- [Changelog](https://fob.freshman.tech/reference/changelog.html)

## 🤝 Contribuir

Relatos de bugs e sugestões de recursos são bem-vindos! Por favor, abra uma issue antes de criar um pull request.

## ⚖ Licença

Criado por Ayooluwa Isaiah e lançado sob os termos da [Licença MIT](../LICENCE).
