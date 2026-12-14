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

Скачайте готовый архив для Linux, macOS или Windows (`amd64` / `arm64`) со страницы [GitHub Releases](https://github.com/ayoisaiah/fob/releases) или соберите из исходников (Go 1.27.5+):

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
fob                       # Запустить интерактивный TUI
fob ls                    # Показать сохранённые аккаунты
fob rm github:work        # Удалить аккаунт
fob --vault work          # Использовать именованное хранилище (создаётся при первом добавлении)
fob vaults                # Показать существующие хранилища
```

### Импорт и экспорт

Импорт и экспорт поддерживают `otpauth`, `stratum`, `aegis` (включая шифрование с `--encrypt`), `2fas`, `google` (`otpauth-migration://`), `bitwarden` и JSON `fob`:

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format aegis --encrypt --output aegis-enc.json
fob export --format otpauth --yes --output accounts.txt
```

## Горячие клавиши TUI

| Клавиша | Действие |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Переместить выбор |
| `/` | Фильтр аккаунтов (`esc` очищает, затем выходит из поиска) |
| `enter` / `c` | Скопировать текущий код |
| `n` | Скопировать следующий код |
| `p` | Закрепить или открепить аккаунт |
| `l` | Немедленно заблокировать хранилище |
| `?` | Показать/скрыть полную справку |
| `q` / `ctrl+c` | Выйти |

Скопированные коды удаляются из буфера обмена по истечении `clipboard_clear` (по умолчанию `60s`), если `fob` всё ещё запущен и в буфере находится этот код.

## Конфигурация и хранение

- **Хранилища:** `$XDG_DATA_HOME/fob/` (`vault.enc` для `default`, `vault-<name>.enc` для именованных хранилищ)
- **Конфиг:** `$XDG_CONFIG_HOME/fob/config.yaml`
- **Переменные окружения:** `FOB_PASS` для неинтерактивной разблокировки и `FOB_BACKUP_PASS` для зашифрованных копий Aegis

Пример `config.yaml`:

```yaml
auto_lock: 5m         # Блокировать TUI при бездействии (0 — отключить)
clipboard_clear: 60s  # Очищать скопированные TOTP-коды через время (0 — отключить)
icons: true           # Показывать иконки Nerd Font в TUI
```

## Безопасность

- **Шифрование:** AES-256-GCM с выводом ключа Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) и случайной 16-байтовой солью для каждого хранилища.
- **Атомарная запись:** Обновление хранилища использует эксклюзивную блокировку файла и `CreateTemp` -> `Sync` -> `Rename`.
- **Резервное копирование:** Храните резервные копии `vault.enc` (и всех `vault-<name>.enc`); восстановление пароля невозможно.
- **Область применения:** Только TOTP (HOTP, Steam Guard и облачная синхронизация не поддерживаются).

## Лицензия

[MIT](../LICENCE)
