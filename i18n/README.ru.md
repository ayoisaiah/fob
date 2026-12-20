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

<h1 align="center">fob — TOTP-аутентификатор для терминала</h1>

`fob` генерирует 2FA-коды TOTP прямо в терминале. Он предоставляет как удобный для скриптов CLI, так и интерактивный TUI с поиском.

![fob TUI](../docs/screenshot.png)

## Установка

Установите на Linux или macOS с помощью:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Или скачайте готовый архив для Linux, macOS или Windows (`amd64` / `arm64`) со страницы [GitHub Releases](https://github.com/ayoisaiah/fob/releases) или соберите из исходников (Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Релизы для Linux также включают пакеты Debian (`.deb`), RPM (`.rpm`), Alpine (`.apk`) и Arch Linux (`.pkg.tar.zst`) для обеих архитектур.

Для самых свежих изменений скачайте [ночную сборку](https://github.com/ayoisaiah/fob/releases/tag/nightly). Она обновляется при пушах в `master` и может содержать ошибки.

## Быстрый старт

### Добавление аккаунта

Скопируйте изображение QR-кода или URI `otpauth://totp/...` в буфер обмена и выполните:

```sh
fob new
fob new qr.png            # Или передайте изображение QR в PNG/JPEG/GIF напрямую
```

Если буфер обмена пуст или недоступен, `fob` переключится на скрытый ввод. Секрет также можно передать через stdin:

```sh
fob new github:work < secret.txt
```

В формате `issuer:account` длина issuer не должна превышать 32 символов, а необязательного account — 64 символов. Эти ограничения действуют также при импорте, переименовании и редактировании.

Флаги: `--digits` (`6`–`8`), `--period` (секунды, по умолчанию `30`), `--algo` (`SHA1`, `SHA256`, `SHA512`), `--force`.

### Генерация кодов

```sh
fob github                # Таблица подходящих аккаунтов
fob github:work --raw     # Голый код для скриптов (точное совпадение)
fob github:work --copy    # Скопировать код в буфер обмена (точное совпадение)
```

### Управление аккаунтами и хранилищами

```sh
fob                       # Запустить интерактивный TUI (поддерживает --search, --privacy)
fob ls                    # Показать сохранённые аккаунты (--json для структурированного вывода)
fob qr github:work        # Показать QR-код для сканирования в терминале
fob mv github:work gh:w   # Переименовать аккаунт без повторного добавления
fob rm github:work        # Удалить аккаунт
fob --vault work          # Использовать именованное хранилище (создаётся при первом добавлении)
fob vaults                # Показать существующие хранилища (--json для структурированного вывода)
fob config init           # Создать config.yaml по умолчанию
fob config edit           # Редактировать config.yaml с последующей проверкой
fob config path           # Вывести путь к config.yaml
```

Автодополнение для оболочки встроено через `fob completion bash|zsh|fish|powershell`.

### Разблокировка через связку ключей ОС

После создания хранилища можно включить автоматическую разблокировку для текущей учётной записи ОС. Другие программы, запущенные от вашего пользователя, могут прочитать сохранённый ключ, пока сеанс разблокирован.

```sh
fob keychain enable
fob keychain status
fob keychain disable
fob --password ls         # Обойти связку ключей для одной команды
fob passwd                # Изменить пароль хранилища
```

Используйте `fob --vault work keychain enable` для именованного хранилища. Для отключения введите текущий пароль хранилища или передайте его через `FOB_PASS`. В Linux требуются `secret-tool` и запущенный Secret Service.

### Импорт и экспорт

Импорт и экспорт поддерживают `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration`), `bitwarden` и JSON `fob`. Экспорт для `fob` и `aegis` по умолчанию шифруется; используйте `--unencrypted` для открытого текста.

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import part1.png part2.jpg   # Импорт скриншотов QR миграции Google (PNG/JPEG/GIF)
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format otpauth --unencrypted --yes --output accounts.txt
```

## Горячие клавиши TUI

| Клавиша | Действие |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Переместить выбор |
| `gg` / `home`, `G` / `end` | Перейти в начало / конец |
| `/` | Фильтр аккаунтов (`esc` очищает, затем выходит из поиска) |
| `enter` / `c` | Скопировать текущий код |
| `y` | Скопировать текущий код и выйти |
| `n` | Скопировать следующий код |
| `p` | Закрепить или открепить аккаунт |
| `J` / `K` | Изменить порядок закреплённых (`1`–`9` копируют закреплённые) |
| `e` | Редактировать аккаунт |
| `Q` | Показать QR-код |
| `v` | Переключить хранилище (если их несколько) |
| `h` | Переключить режим приватности |
| `l` | Немедленно заблокировать хранилище |
| `?` | Показать/скрыть полную справку |
| `q` / `ctrl+c` | Выйти |

Скопированные коды удаляются из буфера обмена по истечении `clipboard_clear` (по умолчанию `30s`), если `fob` всё ещё запущен и в буфере находится этот код.

## Конфигурация и хранение

- **Хранилища:** `$XDG_DATA_HOME/fob/` (`vault.enc` для `default`, `vault-<name>.enc` для именованных хранилищ)
- **Конфиг:** `$XDG_CONFIG_HOME/fob/config.yaml` (создаётся явно через `fob config init`)
- **Выбор хранилища:** `--vault` > `FOB_VAULT` > `default_vault` > `default`
- **Переменные окружения:** `FOB_VAULT`, `FOB_PASS` (приоритет над связкой ключей), `FOB_NEW_PASS`, `FOB_BACKUP_PASS`

Пример `config.yaml`:

```yaml
default_vault: default  # Хранилище по умолчанию, если --vault и FOB_VAULT не заданы
auto_lock: 5m           # Блокировать TUI при бездействии (0 — отключить)
clipboard_clear: 30s    # Очищать скопированные TOTP-коды через время (0 — отключить)
min_validity: 5s        # Ждать следующий код, если оставшееся время меньше
icons: true             # Показывать иконки Nerd Font в TUI
search_on_start: false  # Открывать TUI сразу в режиме поиска
privacy_mode: false     # Скрывать невыбранные или все коды в TUI
```

## Безопасность

- **Шифрование:** AES-256-GCM с выводом ключа Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) и случайной 16-байтовой солью для каждого хранилища.
- **Атомарная запись:** Обновление хранилища использует эксклюзивную блокировку файла и `CreateTemp` -> `Sync` -> `Rename`.
- **Резервное копирование:** Храните резервные копии `vault.enc` (и всех `vault-<name>.enc`); восстановление пароля невозможно.
- **Область применения:** Только TOTP (HOTP, Steam Guard и облачная синхронизация не поддерживаются).

## Лицензия

[MIT](../LICENCE)
