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

<h1 align="center">fob - 終端機 TOTP 驗證器</h1>

**fob** 在終端機中產生 TOTP 2FA 驗證碼，同時提供適合腳本管線使用的 CLI 與支援搜尋的互動式 TUI。以 Go 語言撰寫！

![fob TUI](../docs/screenshot.png)

## fob 提供什麼功能？

- **加密本機保險庫**：使用 AES-256-GCM 與 Argon2id 金鑰衍生（`time=3`、`memory=64 MiB`、`threads=4`）、檔案鎖定與原子寫入保護金鑰。
- **適合腳本的 CLI**：產生純文字驗證碼、複製到剪貼簿，或輸出具備明確結束代碼的結構化 JSON。
- **互動式 TUI**：模糊搜尋、置頂帳戶、隱私模式、即時新增/編輯/刪除，並在終端機顯示可掃描的 QR code。
- **輕鬆匯入帳戶**：支援剪貼簿 QR 圖片、圖片檔案、`otpauth://` URI、stdin 或遮罩提示新增帳戶。
- **具名保險庫與鑰匙圈**：將帳戶隔離至多個保險庫，並可選擇透過作業系統鑰匙圈自動解鎖。
- **多格式備份**：支援匯入與匯出 `fob`、`aegis`、`2fas`、`stratum`、`bitwarden`、`ente`、`freeotp`、`andotp`、`keepassxc`、`otpauth` 與 Google Authenticator 移轉備份。

`fob` 支援 TOTP、HOTP、Steam Guard 與 Yandex.Key (`yaotp`)（不支援雲端同步）。

## ⚡ 安裝

在 Linux 或 macOS 上執行：

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

或從原始碼安裝（需要 Go 1.27.5+）：

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

其他安裝方式（預先編譯封裝檔、`.deb`/`.rpm`/`.apk`/`.pkg.tar.zst` 套件與 nightly 版本）請見[快速入門](https://fob.freshman.tech/guide/getting-started.html)。

fob 使用 [Nerd Font](https://www.nerdfonts.com) 顯示帳號圖示。如果你看到的是空白方框，請安裝其中一款字型，或在設定檔中加入 `icons: false`。執行 `fob config path` 即可查看設定檔的位置。

## 📃 快速連結

- [什麼是 fob？](https://fob.freshman.tech/guide/what-is-fob.html)
- [快速入門](https://fob.freshman.tech/guide/getting-started.html)
- [新增帳戶](https://fob.freshman.tech/guide/enrolling-accounts.html)
- [產生驗證碼](https://fob.freshman.tech/guide/generating-codes.html)
- [互動式 TUI](https://fob.freshman.tech/guide/tui.html)
- [管理保險庫](https://fob.freshman.tech/guide/managing-vaults.html)
- [作業系統鑰匙圈解鎖](https://fob.freshman.tech/guide/keychain.html)
- [匯入與匯出](https://fob.freshman.tech/guide/import-export.html)
- [組態設定](https://fob.freshman.tech/guide/configuration.html)
- [安全性模型](https://fob.freshman.tech/guide/security.html)
- [命令列選項](https://fob.freshman.tech/reference/cli-options.html)
- [環境變數](https://fob.freshman.tech/reference/env-variables.html)
- [結束代碼](https://fob.freshman.tech/reference/exit-codes.html)
- [更新日誌](https://fob.freshman.tech/reference/changelog.html)

## 🤝 參與貢獻

歡迎回報問題與提出功能建議！建立 Pull Request 前請先開啟 Issue。

## ⚖ 授權條款

由 Ayooluwa Isaiah 建立，並依 [MIT 授權條款](../LICENCE)釋出。
