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

**fob** генерирует 2FA-коды TOTP прямо в терминале. Он включает как удобный для скриптов CLI, так и интерактивный TUI с поиском. Написан на Go!

![fob TUI](../docs/screenshot.png)

## Что предлагает fob?

- **Зашифрованные локальные хранилища**: Защищает секреты с помощью AES-256-GCM и Argon2id (`time=3`, `memory=64 MiB`, `threads=4`), блокировки файлов и атомарной записи.
- **CLI для скриптов**: Вывод «сырых» кодов, копирование в буфер обмена и структурированный JSON с разными кодами выхода.
- **Интерактивный TUI**: Нечёткий поиск, закреплённые аккаунты, режим конфиденциальности, добавление/редактирование/удаление на месте и отображение QR-кода в терминале.
- **Удобное добавление**: Добавляйте аккаунты из QR-изображений в буфере обмена, файлов изображений, URI `otpauth://`, stdin или скрытого ввода.
- **Именованные хранилища и связка ключей**: Разделяйте аккаунты по хранилищам и при желании используйте разблокировку через системную связку ключей.
- **Мультиформатные резервные копии**: Импорт и экспорт `fob`, `aegis`, `2fas`, `stratum`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `otpauth` и миграций Google Authenticator.

`fob` поддерживает TOTP, HOTP, Steam Guard и Yandex.Key (`yaotp`) (облачная синхронизация не поддерживается).

## ⚡ Установка

Установка на Linux или macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Или установка из исходного кода (требуется Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Другие способы установки (готовые архивы, пакеты `.deb`/`.rpm`/`.apk`/`.pkg.tar.zst` и nightly-сборки) описаны в [Начале работы](https://fob.freshman.tech/guide/getting-started.html).

Для отображения значков учётных записей fob использует шрифт [Nerd Font](https://www.nerdfonts.com). Если вместо значков видны пустые квадраты, установите один из таких шрифтов или добавьте `icons: false` в файл конфигурации. Команда `fob config path` покажет путь к файлу.

## 📃 Быстрые ссылки

- [Что такое fob?](https://fob.freshman.tech/guide/what-is-fob.html)
- [Начало работы](https://fob.freshman.tech/guide/getting-started.html)
- [Добавление аккаунтов](https://fob.freshman.tech/guide/enrolling-accounts.html)
- [Генерация кодов](https://fob.freshman.tech/guide/generating-codes.html)
- [Интерактивный TUI](https://fob.freshman.tech/guide/tui.html)
- [Управление хранилищами](https://fob.freshman.tech/guide/managing-vaults.html)
- [Разблокировка через связку ключей ОС](https://fob.freshman.tech/guide/keychain.html)
- [Импорт и экспорт](https://fob.freshman.tech/guide/import-export.html)
- [Конфигурация](https://fob.freshman.tech/guide/configuration.html)
- [Модель безопасности](https://fob.freshman.tech/guide/security.html)
- [Параметры командной строки](https://fob.freshman.tech/reference/cli-options.html)
- [Переменные окружения](https://fob.freshman.tech/reference/env-variables.html)
- [Коды выхода](https://fob.freshman.tech/reference/exit-codes.html)
- [История изменений](https://fob.freshman.tech/reference/changelog.html)

## 🤝 Участие в разработке

Сообщения об ошибках и предложения по функциям приветствуются! Пожалуйста, откройте issue перед созданием pull request.

## ⚖ Лицензия

Создано Ayooluwa Isaiah и распространяется под [лицензией MIT](../LICENCE).
