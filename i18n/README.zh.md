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

`fob` 可在終端機中產生 TOTP 2FA 驗證碼，同時提供適合腳本使用的 CLI 與支援搜尋的互動式 TUI。

![fob TUI](../docs/screenshot.png)

## 安裝

從 [GitHub Releases](https://github.com/ayoisaiah/fob/releases) 下載適用於 Linux、macOS 或 Windows（`amd64` / `arm64`）的預編譯壓縮檔，或從原始碼安裝（需 Go 1.27.5+）：

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Linux 發行版也包含適用於兩種架構的 Debian（`.deb`）、RPM（`.rpm`）、Alpine（`.apk`）與 Arch Linux（`.pkg.tar.zst`）套件。

若要體驗尚未發佈的變更，可下載 [nightly 版本](https://github.com/ayoisaiah/fob/releases/tag/nightly)。它會在每次推送至 `master` 時更新，可能包含錯誤。

## 快速開始

### 新增帳號

將 QR Code 圖片或 `otpauth://totp/...` URI 複製到剪貼簿後執行：

```sh
fob new
```

若剪貼簿為空或無法使用，`fob` 會改以遮罩提示輸入。您也可以透過 stdin 傳入密鑰：

```sh
fob new github:work < secret.txt
```

在 `issuer:account` 中，發行者（issuer）最多可包含 32 個字元，選填的帳號（account）最多 64 個字元。此限制同樣適用於匯入、重新命名與編輯。

參數：`--digits`（`6`–`8`）、`--period`（秒，預設 `30`）、`--algo`（`SHA1`、`SHA256`、`SHA512`）、`--force`。

### 產生驗證碼

```sh
fob github                # 顯示符合帳號的表格
fob github:work --raw     # 僅輸出純驗證碼供腳本使用（精確比對）
fob github:work --copy    # 將驗證碼複製到剪貼簿（精確比對）
```

### 管理帳號與保險庫

```sh
fob                       # 啟動互動式 TUI
fob ls                    # 列出已儲存的帳號
fob rm github:work        # 移除帳號
fob --vault work          # 使用具名保險庫（於首次新增時建立）
fob vaults                # 列出本機保險庫
```

### 匯入與匯出

匯入與匯出支援 `otpauth`、`stratum`、`aegis`（含使用 `--encrypt` 加密）、`2fas`、`google`（`otpauth-migration://`）、`bitwarden` 與 `fob` JSON：

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format aegis --encrypt --output aegis-enc.json
fob export --format otpauth --yes --output accounts.txt
```

## TUI 快捷鍵

| 按鍵 | 動作 |
| --- | --- |
| `↑` / `k`、`↓` / `j` | 移動選取項目 |
| `/` | 篩選帳號（按 `esc` 清除，再按一次離開搜尋） |
| `enter` / `c` | 複製目前驗證碼 |
| `n` | 複製下一個驗證碼 |
| `p` | 釘選或取消釘選帳號 |
| `l` | 立即鎖定保險庫 |
| `?` | 切換完整說明 |
| `q` / `ctrl+c` | 離開 |

若 `fob` 仍在執行且剪貼簿中仍是該驗證碼，已複製的驗證碼會在 `clipboard_clear`（預設 `60s`）後自動從剪貼簿清除。

## 設定與儲存

- **保險庫：** `$XDG_DATA_HOME/fob/`（預設為 `vault.enc`，具名保險庫為 `vault-<name>.enc`）
- **設定檔：** `$XDG_CONFIG_HOME/fob/config.yaml`
- **環境變數：** `FOB_PASS` 用於非互動式解鎖，`FOB_BACKUP_PASS` 用於加密的 Aegis 備份

`config.yaml` 範例：

```yaml
auto_lock: 5m         # 閒置後鎖定 TUI（設為 0 停用）
clipboard_clear: 60s  # 延遲後清除已複製的 TOTP 驗證碼（設為 0 停用）
icons: true           # 在 TUI 中顯示 Nerd Font 發行者圖示
```

## 安全性

- **加密：** 使用 AES-256-GCM 與 Argon2id 金鑰衍生（`time=3`、`memory=64 MiB`、`threads=4`），每個保險庫皆有隨機 16 位元組 salt。
- **原子寫入：** 保險庫更新採用獨佔檔案鎖定與 `CreateTemp` -> `Sync` -> `Rename`。
- **備份：** 請妥善備份 `vault.enc`（及所有 `vault-<name>.enc` 檔案）；本工具不提供密碼復原功能。
- **範圍：** 僅支援 TOTP（不支援 HOTP、Steam Guard 與雲端同步）。

## 授權條款

[MIT](../LICENCE)
