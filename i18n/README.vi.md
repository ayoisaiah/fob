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

<h1 align="center">fob - Trình xác thực TOTP cho Terminal</h1>

`fob` tạo mã 2FA TOTP ngay trong terminal của bạn. Công cụ cung cấp cả CLI thân thiện với script và giao diện TUI có tìm kiếm để sử dụng tương tác.

![fob TUI](../docs/screenshot.png)

## Cài đặt

Cài đặt trên Linux hoặc macOS bằng lệnh:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Hoặc tải bản dựng sẵn cho Linux, macOS hoặc Windows (`amd64` / `arm64`) từ [GitHub Releases](https://github.com/ayoisaiah/fob/releases), hoặc cài đặt từ mã nguồn (Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Các bản phát hành Linux cũng bao gồm gói Debian (`.deb`), RPM (`.rpm`), Alpine (`.apk`) và Arch Linux (`.pkg.tar.zst`) cho cả hai kiến trúc.

Đối với các thay đổi chưa phát hành, hãy tải [bản dựng nightly](https://github.com/ayoisaiah/fob/releases/tag/nightly). Bản này được cập nhật khi có push lên `master` và có thể chứa lỗi.

## Bắt đầu nhanh

### Thêm tài khoản

Sao chép ảnh mã QR hoặc URI `otpauth://totp/...` vào clipboard và chạy:

```sh
fob new
fob new qr.png            # Hoặc truyền trực tiếp tệp ảnh QR PNG/JPEG/GIF
```

Nếu clipboard trống hoặc không khả dụng, `fob` sẽ chuyển sang nhập liệu ẩn. Bạn cũng có thể truyền secret qua stdin:

```sh
fob new github:work < secret.txt
```

Trong `issuer:account`, issuer có thể dài tối đa 32 ký tự và account tùy chọn tối đa 64 ký tự. Các giới hạn này cũng áp dụng cho nhập, đổi tên và chỉnh sửa.

Cờ: `--digits` (`6`–`8`), `--period` (giây, mặc định `30`), `--algo` (`SHA1`, `SHA256`, `SHA512`), `--force`.

### Tạo mã

```sh
fob github                # Bảng các tài khoản khớp
fob github:work --raw     # Mã thô cho script (khớp chính xác)
fob github:work --copy    # Sao chép mã vào clipboard (khớp chính xác)
```

### Quản lý tài khoản & kho lưu trữ

```sh
fob                       # Khởi chạy TUI tương tác (hỗ trợ --search, --privacy)
fob ls                    # Liệt kê các tài khoản đã lưu (--json cho đầu ra có cấu trúc)
fob qr github:work        # Hiển thị mã QR có thể quét trong terminal
fob mv github:work gh:w   # Đổi tên tài khoản không cần thêm lại
fob rm github:work        # Xóa tài khoản
fob --vault work          # Dùng kho có tên (tạo khi thêm tài khoản đầu tiên)
fob vaults                # Liệt kê các kho hiện có (--json cho đầu ra có cấu trúc)
fob config init           # Tạo tệp config.yaml mặc định
fob config edit           # Chỉnh sửa config.yaml kèm kiểm tra sau khi lưu
fob config path           # In đường dẫn đến config.yaml
```

Tự động hoàn thành shell được tích hợp sẵn qua `fob completion bash|zsh|fish|powershell`.

### Mở khóa bằng chuỗi khóa hệ điều hành

Sau khi tạo kho, bạn có thể bật mở khóa tự động cho tài khoản hệ điều hành hiện tại. Các chương trình khác chạy dưới tài khoản của bạn có thể đọc được khóa đã lưu trong khi phiên của bạn đang mở khóa.

```sh
fob keychain enable
fob keychain status
fob keychain disable
fob --password ls         # Bỏ qua chuỗi khóa cho một lệnh
fob passwd                # Đổi mật khẩu kho
```

Dùng `fob --vault work keychain enable` cho kho có tên. Để tắt, hãy nhập mật khẩu kho hiện tại khi được hỏi hoặc cung cấp qua `FOB_PASS`. Linux yêu cầu `secret-tool` và Secret Service đang chạy.

### Nhập & xuất

Nhập và xuất hỗ trợ `otpauth`, `stratum`, `aegis`, `2fas`, `google` (`otpauth-migration`), `bitwarden` và JSON của `fob`. Bản xuất được mã hóa mặc định đối với `fob` và `aegis`; dùng `--unencrypted` để xuất dạng văn bản thuần.

```sh
fob import --dry-run backup.json
fob import backup.txt
fob import part1.png part2.jpg   # Nhập ảnh chụp QR di chuyển của Google (PNG/JPEG/GIF)
fob import --format aegis --skip-duplicates - < aegis-export.json

fob export --format fob --output backup.json
fob export --format otpauth --unencrypted --yes --output accounts.txt
```

## Phím tắt TUI

| Phím | Hành động |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Di chuyển vùng chọn |
| `gg` / `home`, `G` / `end` | Nhảy lên đầu / xuống cuối |
| `/` | Lọc tài khoản (`esc` xóa, sau đó thoát tìm kiếm) |
| `enter` / `c` | Sao chép mã hiện tại |
| `y` | Sao chép mã hiện tại và thoát |
| `n` | Sao chép mã tiếp theo |
| `p` | Ghim hoặc bỏ ghim tài khoản |
| `J` / `K` | Sắp xếp lại tài khoản đã ghim (`1`–`9` sao chép tài khoản đã ghim) |
| `e` | Chỉnh sửa tài khoản |
| `Q` | Hiển thị mã QR |
| `v` | Chuyển kho lưu trữ (khi có nhiều kho) |
| `h` | Bật/tắt chế độ riêng tư |
| `l` | Khóa kho ngay lập tức |
| `?` | Bật/tắt trợ giúp đầy đủ |
| `q` / `ctrl+c` | Thoát |

Mã đã sao chép sẽ bị xóa khỏi clipboard sau `clipboard_clear` (mặc định `30s`) nếu `fob` vẫn đang chạy và clipboard vẫn giữ mã đó.

## Cấu hình & lưu trữ

- **Kho lưu trữ:** `$XDG_DATA_HOME/fob/` (`vault.enc` cho `default`, `vault-<name>.enc` cho các kho có tên)
- **Cấu hình:** `$XDG_CONFIG_HOME/fob/config.yaml` (tạo tường minh bằng `fob config init`)
- **Chọn kho:** `--vault` > `FOB_VAULT` > `default_vault` > `default`
- **Biến môi trường:** `FOB_VAULT`, `FOB_PASS` (ưu tiên hơn chuỗi khóa), `FOB_NEW_PASS`, `FOB_BACKUP_PASS`

Ví dụ `config.yaml`:

```yaml
default_vault: default  # Kho mặc định khi chưa đặt --vault và FOB_VAULT
auto_lock: 5m           # Khóa TUI sau thời gian không hoạt động (0 để tắt)
clipboard_clear: 30s    # Xóa mã TOTP đã sao chép sau thời gian chờ (0 để tắt)
min_validity: 5s        # Chờ mã tiếp theo nếu thời gian hiệu lực còn lại ngắn hơn
icons: true             # Hiển thị biểu tượng Nerd Font trong TUI
search_on_start: false  # Tập trung vào ô tìm kiếm khi mở TUI
privacy_mode: false     # Ẩn các mã chưa chọn hoặc toàn bộ mã trong TUI
```

## Bảo mật

- **Mã hóa:** AES-256-GCM với dẫn xuất khóa Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) và salt ngẫu nhiên 16 byte cho mỗi kho.
- **Ghi nguyên tử:** Cập nhật kho sử dụng khóa tệp độc quyền và `CreateTemp` -> `Sync` -> `Rename`.
- **Sao lưu:** Hãy sao lưu `vault.enc` (và mọi tệp `vault-<name>.enc`); không có cơ chế khôi phục mật khẩu.
- **Phạm vi:** Chỉ hỗ trợ TOTP (không hỗ trợ HOTP, Steam Guard và đồng bộ đám mây).

## Giấy phép

[MIT](../LICENCE)
