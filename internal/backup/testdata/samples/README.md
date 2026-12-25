# Sample backups

Backups from other apps, used by `samples_test.go`. All accounts and secrets are
throwaway test data. The password for every encrypted file is `test`.

These files come from the test suites of two GPL-3.0 projects. They are used only
by tests and aren't built into the `fob` binary. The licence is in `LICENSE.GPL-3.0`.

- Aegis: https://github.com/beemdevelopment/Aegis at `d5b5246efee1fa2c0cf2466e3df87a4f8b33a2f8`,
  in `app/src/test/resources/com/beemdevelopment/aegis/importers/`
- Stratum: https://github.com/stratumauth/app at `86c4e7c520ce30a21fa2887f1ae484442f06225d`,
  in `Stratum.Test/data/`

| File                           | Source  | Original name                                  |
| ------------------------------ | ------- | ---------------------------------------------- |
| `2fas_4.0.0.2fas`              | Aegis   | `2fas_authenticator_plain_v3.2fas`             |
| `2fas_5.1.0.2fas`              | Aegis   | `2fas_authenticator_plain_v4.2fas`             |
| `aegis_encrypted.json`         | Aegis   | `aegis_encrypted.json`                         |
| `aegis_plain.json`             | Aegis   | `aegis_plain.json`                             |
| `andotp_encrypted.bin`         | Aegis   | `andotp_encrypted.bin`                         |
| `andotp_plain.json`            | Aegis   | `andotp_plain.json`                            |
| `bitwarden.json`               | Aegis   | `bitwarden.json`                               |
| `bitwarden_authenticator.json` | Stratum | `bitwardenauthenticator.json`                  |
| `ente_encrypted.json`          | Stratum | `ente.encrypted.json`                          |
| `ente_plain.txt`               | Aegis   | `ente_auth.txt`                                |
| `freeotp_plus.json`            | Aegis   | `freeotp_plus.json`                            |
| `google_authenticator.txt`     | Stratum | `googleauthenticator.txt`                      |
| `keepassxc.xml`                | Stratum | `keepass.recyclebin.kdbx` (changed, see below) |
| `otpauth.txt`                  | Aegis   | `plain.txt`                                    |
| `stratum.json`                 | Aegis   | `stratum_plain.json`                           |

## Notes

- `keepassxc.xml` isn't a direct KeePassXC export. It was converted from a KeePassXC
  database with `pykeepass`. Two entries (`Standard:Totp` and `Sha:512`) were moved out of
  the Recycle Bin, and custom icons and attachments were removed. Replace it with a real
  export when possible.
- The other files are unchanged. App versions are in the file name where the file states one.
- `freeotp_plus.json` stores HOTP counters one lower than the other apps' files. Aegis notes
  the same thing in its tests. Import the counter as it is.
- The Google file includes an account called `Long:Period`. Google's format can't store its
  60-second period, so it reads as 30 seconds.
