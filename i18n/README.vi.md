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

**fob** tạo mã 2FA TOTP ngay trong terminal của bạn. Công cụ cung cấp cả CLI thân thiện với script và TUI có tìm kiếm để sử dụng tương tác. Được viết bằng Go!

![fob TUI](../docs/screenshot.png)

## fob cung cấp những gì?

- **Kho lưu trữ cục bộ mã hóa**: Bảo vệ mã bí mật bằng AES-256-GCM và dẫn xuất khóa Argon2id (`time=3`, `memory=64 MiB`, `threads=4`), khóa tệp và ghi nguyên tử.
- **CLI thân thiện với script**: Tạo mã thô, sao chép vào clipboard hoặc xuất JSON có cấu trúc với mã thoát rõ ràng.
- **TUI tương tác**: Tìm kiếm mờ, ghim tài khoản, chế độ riêng tư, thêm/sửa/xóa trực tiếp và hiển thị mã QR ngay trong terminal.
- **Thêm tài khoản dễ dàng**: Thêm từ ảnh QR trong clipboard, tệp ảnh, URI `otpauth://`, stdin hoặc nhập ẩn.
- **Nhiều kho lưu trữ & Keychain**: Tách biệt tài khoản theo nhiều kho và tùy chọn mở khóa qua keychain của hệ điều hành.
- **Sao lưu đa định dạng**: Nhập và xuất `fob`, `aegis`, `2fas`, `stratum`, `bitwarden`, `ente`, `freeotp`, `andotp`, `keepassxc`, `otpauth` và bản di chuyển Google Authenticator.

`fob` hỗ trợ TOTP, HOTP, Steam Guard và Yandex.Key (`yaotp`) (không hỗ trợ đồng bộ đám mây).

## ⚡ Cài đặt

Cài đặt trên Linux hoặc macOS bằng:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

Hoặc cài đặt từ mã nguồn (yêu cầu Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

Các tùy chọn cài đặt khác (gói biên dịch sẵn, gói `.deb`/`.rpm`/`.apk`/`.pkg.tar.zst` và bản nightly) được ghi lại trong [Bắt đầu](https://fob.freshman.tech/guide/getting-started.html).

fob dùng phông chữ [Nerd Font](https://www.nerdfonts.com) để hiển thị biểu tượng tài khoản. Nếu bạn thấy các ô vuông trống, hãy cài một trong các phông chữ này hoặc thêm `icons: false` vào tệp cấu hình. Lệnh `fob config path` cho biết vị trí của tệp.

## 📃 Liên kết nhanh

- [fob là gì?](https://fob.freshman.tech/guide/what-is-fob.html)
- [Bắt đầu](https://fob.freshman.tech/guide/getting-started.html)
- [Thêm tài khoản](https://fob.freshman.tech/guide/enrolling-accounts.html)
- [Tạo mã](https://fob.freshman.tech/guide/generating-codes.html)
- [TUI tương tác](https://fob.freshman.tech/guide/tui.html)
- [Quản lý kho lưu trữ](https://fob.freshman.tech/guide/managing-vaults.html)
- [Mở khóa bằng Keychain hệ điều hành](https://fob.freshman.tech/guide/keychain.html)
- [Nhập & Xuất](https://fob.freshman.tech/guide/import-export.html)
- [Cấu hình](https://fob.freshman.tech/guide/configuration.html)
- [Mô hình bảo mật](https://fob.freshman.tech/guide/security.html)
- [Tùy chọn dòng lệnh](https://fob.freshman.tech/reference/cli-options.html)
- [Biến môi trường](https://fob.freshman.tech/reference/env-variables.html)
- [Mã thoát](https://fob.freshman.tech/reference/exit-codes.html)
- [Nhật ký thay đổi](https://fob.freshman.tech/reference/changelog.html)

## 🤝 Đóng góp

Mọi báo cáo lỗi và đề xuất tính năng đều được chào đón! Vui lòng mở issue trước khi tạo pull request.

## ⚖ Giấy phép

Được tạo bởi Ayooluwa Isaiah và phát hành theo [Giấy phép MIT](../LICENCE).
