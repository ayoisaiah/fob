package backup_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/backup"
)

const wrongPassword = "wrong"

func TestStratumEncryptedBackupRoundTrip(t *testing.T) {
	t.Parallel()

	entries := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkEmail,
			Secret:    testBackupSecret,
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
		},
		{
			Issuer:    testCloudflareIssuer,
			Account:   testOpsEmail,
			Secret:    testSecondSecret,
			Algorithm: account.AlgoSHA256,
			Digits:    8,
			Period:    60,
		},
	}

	const password = "stratum-test-password"

	data, err := backup.Encrypt(entries, backup.FormatStratum, password)
	if err != nil {
		t.Fatalf("Encrypt(stratum) failed: %v", err)
	}

	if !bytes.HasPrefix(data, []byte("AUTHENTICATORPRO")) {
		t.Fatalf("encrypted stratum backup missing AUTHENTICATORPRO header")
	}

	for _, format := range []string{backup.FormatAuto, backup.FormatStratum} {
		parsed, skipped, err := backup.Parse(
			data,
			format,
			func() (string, error) { return password, nil },
		)
		if err != nil {
			t.Fatalf("Parse(stratum %s) failed: %v", format, err)
		}

		if len(skipped) != 0 || len(parsed) != len(entries) {
			t.Fatalf(
				"Parse(stratum %s) got %d (skipped %d), want %d",
				format,
				len(parsed),
				len(skipped),
				len(entries),
			)
		}

		for i, want := range entries {
			got := parsed[i]
			if got.Issuer != want.Issuer || got.Account != want.Account ||
				got.Secret != want.Secret || got.Algorithm != want.Algorithm ||
				got.Digits != want.Digits || got.Period != want.Period {
				t.Errorf("entry %d mismatch: got %+v, want %+v", i, got, want)
			}
		}
	}

	t.Run("rejects wrong password", func(t *testing.T) {
		t.Parallel()

		if _, _, err := backup.Parse(data, backup.FormatStratum, func() (string, error) { return wrongPassword, nil }); err == nil {
			t.Fatal("expected error for wrong password")
		}
	})

	t.Run("rejects empty password", func(t *testing.T) {
		t.Parallel()

		if _, err := backup.Encrypt(entries, backup.FormatStratum, ""); err == nil {
			t.Fatal("expected error for empty encrypt password")
		}

		if _, _, err := backup.Parse(data, backup.FormatStratum, func() (string, error) { return "", nil }); err == nil {
			t.Fatal("expected error for empty decrypt password")
		}
	})

	t.Run("rejects missing password callback", func(t *testing.T) {
		t.Parallel()

		if _, _, err := backup.Parse(data, backup.FormatStratum, nil); err == nil {
			t.Fatal("expected error when password callback is nil")
		}
	})

	t.Run("rejects truncated backup", func(t *testing.T) {
		t.Parallel()

		truncated := append([]byte("AUTHENTICATORPRO"), make([]byte, 10)...)
		if _, _, err := backup.Parse(truncated, backup.FormatStratum, func() (string, error) { return password, nil }); err == nil {
			t.Fatal("expected error for truncated encrypted backup")
		}
	})

	t.Run("decrypts legacy AuthenticatorPro CBC backup", func(t *testing.T) {
		t.Parallel()

		plain, err := backup.Write(entries, backup.FormatStratum)
		if err != nil {
			t.Fatalf("Write(stratum) failed: %v", err)
		}

		salt := bytes.Repeat([]byte{0x11}, 20)
		iv := bytes.Repeat([]byte{0x22}, 16)

		key, err := pbkdf2.Key(sha1.New, password, salt, 64_000, 32)
		if err != nil {
			t.Fatal(err)
		}

		block, err := aes.NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}

		padLen := aes.BlockSize - (len(plain) % aes.BlockSize)
		padded := make([]byte, len(plain)+padLen)
		copy(padded, plain)

		for i := len(plain); i < len(padded); i++ {
			padded[i] = byte(padLen)
		}

		ct := make([]byte, len(padded))
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)

		const legacyHeader = "AuthenticatorPro"

		legacy := make([]byte, 0, len(legacyHeader)+len(salt)+len(iv)+len(ct))
		legacy = append(legacy, legacyHeader...)
		legacy = append(legacy, salt...)
		legacy = append(legacy, iv...)
		legacy = append(legacy, ct...)

		for _, format := range []string{backup.FormatAuto, backup.FormatStratum} {
			parsed, skipped, err := backup.Parse(
				legacy,
				format,
				func() (string, error) { return password, nil },
			)
			if err != nil {
				t.Fatalf("Parse(legacy stratum %s) failed: %v", format, err)
			}

			if len(skipped) != 0 || len(parsed) != len(entries) {
				t.Fatalf(
					"got %d entries (skipped %d), want %d",
					len(parsed),
					len(skipped),
					len(entries),
				)
			}
		}

		if _, _, err := backup.Parse(legacy, backup.FormatStratum, func() (string, error) { return wrongPassword, nil }); err == nil {
			t.Fatal("expected error for wrong password on legacy backup")
		}
	})
}

func TestEnteEncryptedBackupRoundTrip(t *testing.T) {
	t.Parallel()

	entries := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkEmail,
			Secret:    testBackupSecret,
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
		},
		{
			Issuer:    testCloudflareIssuer,
			Account:   testOpsEmail,
			Secret:    "GEZDGNBVGY3TQOJQ",
			Algorithm: account.AlgoSHA256,
			Digits:    8,
			Period:    60,
		},
	}

	const password = "ente-test-password"

	data, err := backup.Encrypt(entries, backup.FormatEnte, password)
	if err != nil {
		t.Fatalf("Encrypt(ente) failed: %v", err)
	}

	for _, format := range []string{backup.FormatAuto, backup.FormatEnte} {
		parsed, skipped, err := backup.Parse(
			data,
			format,
			func() (string, error) { return password, nil },
		)
		if err != nil {
			t.Fatalf("Parse(ente %s) failed: %v", format, err)
		}

		if len(skipped) != 0 || len(parsed) != len(entries) {
			t.Fatalf(
				"Parse(ente %s) got %d (skipped %d), want %d",
				format,
				len(parsed),
				len(skipped),
				len(entries),
			)
		}

		for i, want := range entries {
			got := parsed[i]
			if got.Issuer != want.Issuer || got.Account != want.Account ||
				got.Secret != want.Secret || got.Algorithm != want.Algorithm ||
				got.Digits != want.Digits || got.Period != want.Period {
				t.Errorf("entry %d mismatch: got %+v, want %+v", i, got, want)
			}
		}
	}

	t.Run("rejects wrong password", func(t *testing.T) {
		t.Parallel()

		if _, _, err := backup.Parse(data, backup.FormatEnte, func() (string, error) { return wrongPassword, nil }); err == nil {
			t.Fatal("expected error for wrong password")
		}
	})

	t.Run("rejects empty password", func(t *testing.T) {
		t.Parallel()

		if _, err := backup.Encrypt(entries, backup.FormatEnte, ""); err == nil {
			t.Fatal("expected error for empty encrypt password")
		}

		if _, _, err := backup.Parse(data, backup.FormatEnte, func() (string, error) { return "", nil }); err == nil {
			t.Fatal("expected error for empty decrypt password")
		}
	})

	t.Run("rejects excessive argon2 params", func(t *testing.T) {
		t.Parallel()

		bad := `{"version":1,"kdfParams":{"memLimit":9999999999,"opsLimit":3,"salt":"AAAAAAAAAAAAAAAAAAAAAA=="},"encryptedData":"AAAA","encryptionNonce":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`
		if _, _, err := backup.Parse([]byte(bad), backup.FormatEnte, func() (string, error) { return password, nil }); err == nil {
			t.Fatal("expected error for excessive memLimit")
		}
	})

	t.Run("rejects missing password callback", func(t *testing.T) {
		t.Parallel()

		if _, _, err := backup.Parse(data, backup.FormatEnte, nil); err == nil {
			t.Fatal("expected error when password callback is nil")
		}
	})
}

func TestFreeOTPParsing(t *testing.T) {
	t.Parallel()

	// "JBSWY3DPEHPK3PXP" decoded to signed bytes.
	payload := `{
		"Tokens": [
			{
				"type": "TOTP",
				"algo": "SHA1",
				"digits": 6,
				"period": 30,
				"issuerExt": "GitHub",
				"issuerInt": "github-int",
				"label": "work@example.com",
				"secret": [72, 101, 108, 108, 111, 33, -34, -83, -66, -17]
			},
			{
				"type": "HOTP",
				"algo": "SHA1",
				"digits": 6,
				"issuerExt": "SkipMe",
				"label": "counter",
				"secret": [72, 101, 108, 108, 111]
			}
		]
	}`

	entries, skipped, err := backup.Parse([]byte(payload), backup.FormatAuto, nil)
	if err != nil {
		t.Fatalf("Parse(freeotp) failed: %v", err)
	}

	if len(skipped) != 1 || len(entries) != 1 {
		t.Fatalf("got %d entries (skipped %d), want 1 (skipped 1)", len(entries), len(skipped))
	}

	if entries[0].Issuer != testGitHubIssuer || entries[0].Account != "work@example.com" ||
		entries[0].Secret != testBackupSecret {
		t.Errorf("unexpected entry: %+v", entries[0])
	}
}

func TestAndOTPBinaryWhitespace(t *testing.T) {
	t.Parallel()

	// This encrypted backup ends in 0x0a, part of the authentication tag.
	data, err := base64.StdEncoding.DecodeString(
		"AAGGoAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAIeXus7c9V4tu5WFLjP62qEF3731pGtGNfGzzG1vcfXnMqk0IbAZ7TMOX9IjYBrLS8qxKh4j6+sOL7EIyywBJCg==",
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, format := range []string{backup.FormatAuto, backup.FormatAndOTP} {
		got, _, err := backup.Parse(
			data,
			format,
			func() (string, error) { return samplePassword, nil },
		)
		if err != nil || len(got) != 1 || got[0].Issuer != "test" {
			t.Errorf("failed to restore andOTP with format %s: %v", format, err)
		}
	}
}

func TestAndOTPEncryptedAndFiltering(t *testing.T) {
	t.Parallel()

	entries := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkEmail,
			Secret:    testBackupSecret,
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
		},
		{
			Issuer:    testCloudflareIssuer,
			Account:   testOpsEmail,
			Secret:    testSecondSecret,
			Algorithm: account.AlgoSHA256,
			Digits:    8,
			Period:    60,
		},
	}

	const password = "andotp-test-password"

	enc, err := backup.Encrypt(entries, backup.FormatAndOTP, password)
	if err != nil {
		t.Fatalf("Encrypt(andotp) failed: %v", err)
	}

	parsed, skipped, err := backup.Parse(
		enc,
		backup.FormatAndOTP,
		func() (string, error) { return password, nil },
	)
	if err != nil {
		t.Fatalf("Parse(andotp encrypted) failed: %v", err)
	}

	if len(skipped) != 0 || len(parsed) != len(entries) {
		t.Fatalf("got %d entries (skipped %d), want %d", len(parsed), len(skipped), len(entries))
	}

	for i, want := range entries {
		got := parsed[i]
		if got.Issuer != want.Issuer || got.Account != want.Account ||
			got.Secret != want.Secret || got.Algorithm != want.Algorithm ||
			got.Digits != want.Digits || got.Period != want.Period {
			t.Errorf("entry %d mismatch: got %+v, want %+v", i, got, want)
		}
	}

	t.Run("rejects wrong password", func(t *testing.T) {
		t.Parallel()

		if _, _, err := backup.Parse(enc, backup.FormatAndOTP, func() (string, error) { return wrongPassword, nil }); err == nil {
			t.Fatal("expected error for wrong password")
		}
	})

	t.Run(
		"mixed-case fields preserve settings and skip HOTP without a counter",
		func(t *testing.T) {
			t.Parallel()

			plain := `[
			{"secret":"` + testBackupSecret + `","issuer":"GitHub","label":"a","type":"TOTP","Algorithm":"SHA256","Digits":8,"Period":60},
			{"secret":"` + testSecondSecret + `","issuer":"HOTP","label":"b","Type":"HOTP","algorithm":"SHA1","digits":6,"period":30}
		]`

			got, skipped, err := backup.Parse([]byte(plain), backup.FormatAuto, nil)
			if err != nil {
				t.Fatalf("Parse(andotp plaintext) failed: %v", err)
			}

			if len(skipped) != 1 || len(got) != 1 || got[0].Issuer != testGitHubIssuer {
				t.Fatalf(
					"got %d entries, skipped %d, want only GitHub and one skipped",
					len(got),
					len(skipped),
				)
			}

			if got[0].Algorithm != account.AlgoSHA256 || got[0].Digits != 8 || got[0].Period != 60 {
				t.Fatal("mixed-case OTP settings were lost")
			}
		},
	)

	t.Run("rejects truncated encrypted backup", func(t *testing.T) {
		t.Parallel()

		if _, _, err := backup.Parse([]byte("short"), backup.FormatAndOTP, func() (string, error) { return password, nil }); err == nil {
			t.Fatal("expected error for truncated encrypted backup")
		}
	})
}

func TestKeePassXCParsing(t *testing.T) {
	t.Parallel()

	t.Run("csv with otpauth uri and raw secret", func(t *testing.T) {
		t.Parallel()

		csvData := `Group,Title,Username,Password,URL,Notes,TOTP
Root,GitHub,work@example.com,pw,https://github.com,,otpauth://totp/GitHub:work%40example.com?secret=` + testBackupSecret + `&issuer=GitHub
Root,Cloudflare,ops@example.com,pw,https://cloudflare.com,,` + testSecondSecret + `
Root,NoTOTP,none,pw,,,
Root,Steam,gamer,pw,,,steam://` + testBackupSecret + `
`

		entries, skipped, err := backup.Parse([]byte(csvData), backup.FormatAuto, nil)
		if err != nil {
			t.Fatalf("Parse(keepassxc csv) failed: %v", err)
		}

		if len(skipped) != 0 || len(entries) != 3 || entries[2].Type != account.TypeSteam ||
			entries[2].Digits != 5 {
			t.Fatal("expected a Steam entry from the steam URI")
		}

		if entries[0].Issuer != testGitHubIssuer || entries[0].Secret != testBackupSecret {
			t.Errorf("unexpected entry 0: %+v", entries[0])
		}

		if entries[1].Issuer != testCloudflareIssuer || entries[1].Account != "ops@example.com" ||
			entries[1].Secret != testSecondSecret {
			t.Errorf("unexpected entry 1: %+v", entries[1])
		}
	})

	t.Run("xml with otp uri and TimeOtp fields", func(t *testing.T) {
		t.Parallel()

		xmlData := `<?xml version="1.0" encoding="utf-8"?>
<KeePassFile>
  <Root>
    <Group>
      <Name>Root</Name>
      <Entry>
        <String><Key>Title</Key><Value>GitHub</Value></String>
        <String><Key>UserName</Key><Value>work@example.com</Value></String>
        <String><Key>otp</Key><Value>otpauth://totp/GitHub:work%40example.com?secret=` + testBackupSecret + `&amp;issuer=GitHub</Value></String>
      </Entry>
      <Group>
        <Name>Sub</Name>
        <Entry>
          <String><Key>Title</Key><Value>Cloudflare</Value></String>
          <String><Key>UserName</Key><Value>ops@example.com</Value></String>
          <String><Key>TimeOtp-Secret-Base32</Key><Value>` + testSecondSecret + `</Value></String>
          <String><Key>TimeOtp-Length</Key><Value>8</Value></String>
          <String><Key>TimeOtp-Period</Key><Value>60</Value></String>
          <String><Key>TimeOtp-Algorithm</Key><Value>HMAC-SHA-256</Value></String>
        </Entry>
        <Entry>
          <String><Key>Title</Key><Value>NoOTP</Value></String>
          <String><Key>UserName</Key><Value>nobody</Value></String>
        </Entry>
      </Group>
    </Group>
  </Root>
</KeePassFile>`

		entries, skipped, err := backup.Parse([]byte(xmlData), backup.FormatAuto, nil)
		if err != nil {
			t.Fatalf("Parse(keepassxc xml) failed: %v", err)
		}

		if len(skipped) != 0 || len(entries) != 2 {
			t.Fatalf("got %d entries (skipped %d), want 2 (skipped 0)", len(entries), len(skipped))
		}

		if entries[0].Issuer != testGitHubIssuer || entries[0].Secret != testBackupSecret {
			t.Errorf("unexpected entry 0: %+v", entries[0])
		}

		if entries[1].Issuer != testCloudflareIssuer || entries[1].Digits != 8 ||
			entries[1].Period != 60 || entries[1].Algorithm != account.AlgoSHA256 {
			t.Errorf("unexpected entry 1: %+v", entries[1])
		}

		sha512 := strings.Replace(xmlData, "HMAC-SHA-256", "HMAC-SHA-512", 1)

		got, _, err := backup.Parse([]byte(sha512), backup.FormatAuto, nil)
		if err != nil || len(got) != 2 || got[1].Algorithm != account.AlgoSHA512 {
			t.Errorf("failed to import HMAC-SHA-512: %v", err)
		}

		for field, value := range map[string]string{"TimeOtp-Length": "8", "TimeOtp-Period": "60"} {
			prefix := field + "</Key><Value>"
			bad := strings.Replace(xmlData, prefix+value, prefix+testBackupSecret, 1)

			got, skipped, err := backup.Parse([]byte(bad), backup.FormatAuto, nil)
			if err != nil || len(got) != 1 || len(skipped) != 1 ||
				!strings.Contains(skipped[0].Reason, field) ||
				strings.Contains(skipped[0].Reason, testBackupSecret) {
				t.Errorf(
					"expected sanitized skip for %s: got=%d skipped=%+v err=%v",
					field,
					len(got),
					skipped,
					err,
				)
			}
		}
	})
}

func TestKeePassXCRecycleBinAndUnsupportedFields(t *testing.T) {
	t.Parallel()

	xmlData := `<?xml version="1.0" encoding="utf-8"?>
<KeePassFile>
  <Meta>
    <RecycleBinUUID>bin-uuid-1234==</RecycleBinUUID>
  </Meta>
  <Root>
    <Group>
      <UUID>root-uuid</UUID>
      <Entry>
        <String><Key>Title</Key><Value>Kept</Value></String>
        <String><Key>TimeOtp-Secret-Base32</Key><Value>` + testBackupSecret + `</Value></String>
      </Entry>
      <Entry>
        <String><Key>Title</Key><Value>HexEntry</Value></String>
        <String><Key>TimeOtp-Secret-Hex</Key><Value>48656c6c6f</Value></String>
      </Entry>
      <Entry>
        <String><Key>Title</Key><Value>B64Entry</Value></String>
        <String><Key>TimeOtp-Secret-Base64</Key><Value>SGVsbG8=</Value></String>
      </Entry>
      <Entry>
        <String><Key>Title</Key><Value>HotpEntry</Value></String>
        <String><Key>HmacOtp-Secret-Base32</Key><Value>` + testSecondSecret + `</Value></String>
        <String><Key>HmacOtp-Counter</Key><Value>1</Value></String>
      </Entry>
      <Group>
        <UUID>bin-uuid-1234==</UUID>
        <Entry>
          <String><Key>Title</Key><Value>Deleted</Value></String>
          <String><Key>TimeOtp-Secret-Base32</Key><Value>` + testSecondSecret + `</Value></String>
        </Entry>
      </Group>
    </Group>
  </Root>
</KeePassFile>`

	entries, skipped, err := backup.Parse([]byte(xmlData), backup.FormatAuto, nil)
	if err != nil {
		t.Fatalf("Parse(keepassxc xml) failed: %v", err)
	}

	if len(entries) != 1 || entries[0].Issuer != "Kept" {
		t.Fatalf("got entries %+v, want only Kept", entries)
	}

	if len(skipped) != 3 {
		t.Fatalf("got %d skipped entries (%+v), want 3", len(skipped), skipped)
	}

	wantNames := map[string]bool{
		"HexEntry":  false,
		"B64Entry":  false,
		"HotpEntry": false,
	}
	for _, s := range skipped {
		if _, ok := wantNames[s.Name]; !ok {
			t.Errorf("unexpected skipped entry %+v", s)
		}

		wantNames[s.Name] = true
	}

	for name, seen := range wantNames {
		if !seen {
			t.Errorf("expected %s to be reported as skipped", name)
		}
	}
}

func TestStratumBinaryWhitespace(t *testing.T) {
	t.Parallel()
	// The final 0x0a belongs to the encrypted backup.
	data, err := base64.StdEncoding.DecodeString(
		"QVVUSEVOVElDQVRPUlBSTwAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAGLH7biX3d372YPAaqTjHadzN8DOjKmYEpQjEtWeuG6v0kGbVtBpo6VD8864t/UADkxy+xffCY13kVAZBN0xc+J/Xiwonkq7wwjpkhYGgJW7/t96dQa6Ccc6tjb3kCzOlM3E3isD4YkAnYAWJmrrUPYkE22k2naTi3TRuk+xRalmxwgu2K9iuP9rjB+9flRUDisq2RMDlLZ2800K",
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, format := range []string{backup.FormatAuto, backup.FormatStratum} {
		got, _, err := backup.Parse(
			data,
			format,
			func() (string, error) { return samplePassword, nil },
		)
		if err != nil || len(got) != 1 || got[0].Issuer != "test" {
			t.Errorf("failed to restore Stratum with format %s: %v", format, err)
		}
	}
}
