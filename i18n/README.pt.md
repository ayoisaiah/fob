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

<h1 align="center">fob - Autenticador TOTP para Terminal</h1>

`fob` gera códigos 2FA TOTP no seu terminal. Ele oferece uma CLI amigável para scripts e uma TUI com busca para uso interativo.

![fob TUI](../docs/screenshot.png)

## Instalação

Instale no Linux ou macOS com:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Ou baixe um arquivo pré-compilado para Linux, macOS ou Windows (`amd64` / `arm64`) em [GitHub Releases](https://github.com/ayoisaiah/fob/releases), ou instale a partir do código-fonte (Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

As versões para Linux também incluem pacotes Debian (`.deb`), RPM (`.rpm`), Alpine (`.apk`) e Arch Linux (`.pkg.tar.zst`) para ambas as arquiteturas.

Para alterações ainda não lançadas, baixe o [build nightly](https://github.com/ayoisaiah/fob/releases/tag/nightly). Ele é atualizado a cada push em `master` e pode conter bugs.

## Início rápido

### Cadastrar uma conta

Copie uma imagem de QR code ou uma URI `otpauth://totp/...` para a área de transferência e execute:

```sh
fob new
fob new qr.png            # Ou passe diretamente uma imagem QR PNG/JPEG/GIF
```

Se a área de transferência estiver vazia ou indisponível, o `fob` solicita os dados de forma mascarada. Você também pode enviar um segredo via stdin:

```sh
fob new github:work < secret.txt
```

Em `issuer:account`, o emissor pode ter até 32 caracteres e a conta opcional até 64. Esses limites também se aplicam a importações, renomeações e edições.

Flags: `--digits` (`6`–`8`), `--period` (segundos, padrão `30`), `--algo` (`SHA1`, `SHA256`, `SHA512`), `--force`.

### Gerar códigos

```sh
fob github                # Tabela de contas correspondentes
fob github:work --raw     # Código puro para scripts (correspondência exata)
fob github:work --copy    # Copiar código para a área de transferência (correspondência exata)
```

### Gerenciar contas e cofres

```sh
fob                       # Iniciar a TUI interativa (suporta --search, --privacy)
fob ls                    # Listar contas cadastradas (--json para saída estruturada)
fob qr github:work        # Exibir um código QR escaneável no terminal
fob mv github:work gh:w   # Renomear uma conta sem recadastrar
fob rm github:work        # Remover uma conta
fob --vault work          # Usar um cofre nomeado (criado no primeiro cadastro)
fob vaults                # Listar cofres existentes (--json para saída estruturada)
fob config init           # Criar um config.yaml padrão
fob config edit           # Editar config.yaml com validação após edição
fob config path           # Exibir o caminho do config.yaml
```

O autocompletar de shell está integrado via `fob completion bash|zsh|fish|powershell`.

### Desbloquear com o chaveiro do sistema

Após criar um cofre, você pode ativar o desbloqueio automático para sua conta atual do sistema operacional. Outros programas em execução como você podem conseguir ler a chave armazenada enquanto sua sessão estiver desbloqueada.

```sh
fob keychain enable
fob keychain status
fob keychain disable
fob --password ls         # Ignorar o chaveiro em um comando
fob passwd                # Alterar a senha do cofre
```

Use `fob --vault work keychain enable` para um cofre nomeado. Para desativar, informe a senha atual do cofre ou forneça-a via `FOB_PASS`. No Linux é necessário `secret-tool` e um Secret Service em execução.

### Importação e exportação

A importação e exportação suportam `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration`), `bitwarden` e JSON do `fob`. As exportações são criptografadas por padrão para `fob` e `aegis`; use `--unencrypted` para saída em texto simples.

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import part1.png part2.jpg   # Importar capturas QR de migração do Google (PNG/JPEG/GIF)
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format otpauth --unencrypted --yes --output accounts.txt
```

## Atalhos da TUI

| Tecla | Ação |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Mover seleção |
| `gg` / `home`, `G` / `end` | Ir para o início / fim |
| `/` | Filtrar contas (`esc` limpa, depois sai da busca) |
| `enter` / `c` | Copiar código atual |
| `y` | Copiar código atual e sair |
| `n` | Copiar próximo código |
| `p` | Fixar ou desafixar conta |
| `J` / `K` | Reordenar contas fixadas (`1`–`9` copiam fixadas) |
| `e` | Editar conta |
| `Q` | Mostrar código QR |
| `v` | Trocar de cofre (quando há vários cofres) |
| `h` | Alternar modo de privacidade |
| `l` | Bloquear cofre imediatamente |
| `?` | Alternar ajuda completa |
| `q` / `ctrl+c` | Sair |

Os códigos copiados são removidos da área de transferência após `clipboard_clear` (padrão `30s`) se o `fob` ainda estiver em execução e a área de transferência ainda contiver esse código.

## Configuração e armazenamento

- **Cofres:** `$XDG_DATA_HOME/fob/` (`vault.enc` para `default`, `vault-<name>.enc` para cofres nomeados)
- **Configuração:** `$XDG_CONFIG_HOME/fob/config.yaml` (criado explicitamente via `fob config init`)
- **Seleção de cofre:** `--vault` > `FOB_VAULT` > `default_vault` > `default`
- **Variáveis de ambiente:** `FOB_VAULT`, `FOB_PASS` (tem precedência sobre o chaveiro), `FOB_NEW_PASS`, `FOB_BACKUP_PASS`

Exemplo de `config.yaml`:

```yaml
default_vault: default  # Cofre padrão quando --vault e FOB_VAULT não estão definidos
auto_lock: 5m           # Bloquear TUI após inatividade (0 para desativar)
clipboard_clear: 30s    # Limpar códigos TOTP copiados após atraso (0 para desativar)
min_validity: 5s        # Aguardar o próximo código se a validade restante for menor
icons: true             # Mostrar ícones Nerd Font do emissor na TUI
search_on_start: false  # Focar a busca ao iniciar a TUI
privacy_mode: false     # Ocultar códigos não selecionados ou todos na TUI
```

## Segurança

- **Criptografia:** AES-256-GCM com derivação de chave Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) e um salt aleatório de 16 bytes por cofre.
- **Escritas atômicas:** Atualizações do cofre usam bloqueio exclusivo de arquivo e `CreateTemp` -> `Sync` -> `Rename`.
- **Backups:** Mantenha `vault.enc` (e quaisquer arquivos `vault-<name>.enc`) em backup; não há recuperação de senha.
- **Escopo:** Somente TOTP (HOTP, Steam Guard e sincronização na nuvem não são suportados).

## Licença

[MIT](../LICENCE)
