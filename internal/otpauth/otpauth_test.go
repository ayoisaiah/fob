package otpauth_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

const testQRSecret = "JBSWY3DPEHPK3PXP"

func TestParseURI(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		uri     string
		wantErr bool
	}{
		{
			name: "valid full totp uri",
			uri:  "otpauth://totp/GitHub:alice@example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub&algorithm=SHA256&digits=8&period=60",
		},
		{
			name:    "invalid scheme",
			uri:     "https://example.com/?secret=JBSWY3DPEHPK3PXP",
			wantErr: true,
		},
		{
			name:    "unsupported otp type",
			uri:     "otpauth://bogus/GitHub:alice?secret=JBSWY3DPEHPK3PXP",
			wantErr: true,
		},
		{
			name:    "missing secret",
			uri:     "otpauth://totp/GitHub:alice",
			wantErr: true,
		},
		{
			name:    "invalid digits",
			uri:     "otpauth://totp/GitHub:alice?secret=JBSWY3DPEHPK3PXP&digits=9",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := otpauth.ParseURI(tc.uri)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseURI() err=%v, wantErr=%v", err, tc.wantErr)
			}

			if tc.wantErr {
				return
			}

			if got.Issuer != "GitHub" || got.Account != "alice@example.com" ||
				got.Secret != testQRSecret || got.Algorithm != account.AlgoSHA256 ||
				got.Digits != 8 || got.Period != 60 {
				t.Fatalf("unexpected entry: %+v", got)
			}
		})
	}
}

func TestDecodeQRImage(t *testing.T) {
	t.Parallel()

	const rawURI = "otpauth://totp/Acme:bob?secret=JBSWY3DPEHPK3PXP&issuer=Acme"

	matrix, err := qrcode.NewQRCodeWriter().
		Encode(rawURI, gozxing.BarcodeFormat_QR_CODE, 256, 256, nil)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, matrix); err != nil {
		t.Fatal(err)
	}

	entry, err := otpauth.DecodeQRImage(buf.Bytes())
	if err != nil {
		t.Fatalf("DecodeQRImage: %v", err)
	}

	if entry.Issuer != "Acme" || entry.Account != "bob" || entry.Secret != testQRSecret {
		t.Fatalf("unexpected QR entry: %+v", entry)
	}
}

func TestDecodeQRImage_Formats(t *testing.T) {
	t.Parallel()

	const rawURI = "otpauth://totp/Acme:carol?secret=JBSWY3DPEHPK3PXP&issuer=Acme"

	matrix, err := qrcode.NewQRCodeWriter().
		Encode(rawURI, gozxing.BarcodeFormat_QR_CODE, 256, 256, nil)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		encode func(*bytes.Buffer) error
		name   string
	}{
		{name: "png", encode: func(b *bytes.Buffer) error { return png.Encode(b, matrix) }},
		{
			name:   "jpeg",
			encode: func(b *bytes.Buffer) error { return jpeg.Encode(b, matrix, &jpeg.Options{Quality: 95}) },
		},
		{name: "gif", encode: func(b *bytes.Buffer) error { return gif.Encode(b, matrix, nil) }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			if err := tc.encode(&buf); err != nil {
				t.Fatal(err)
			}

			if !otpauth.IsImageData(buf.Bytes()) {
				t.Fatalf("IsImageData returned false for %s", tc.name)
			}

			entry, err := otpauth.DecodeQRImage(buf.Bytes())
			if err != nil {
				t.Fatalf("DecodeQRImage(%s): %v", tc.name, err)
			}

			if entry.Issuer != "Acme" || entry.Account != "carol" ||
				entry.Secret != testQRSecret {
				t.Fatalf("unexpected entry from %s: %+v", tc.name, entry)
			}
		})
	}

	if otpauth.IsImageData([]byte("otpauth://totp/Acme:carol?secret=JBSWY3DPEHPK3PXP")) {
		t.Fatal("IsImageData returned true for plain text URI")
	}
}

func TestDecodeQRImage_MigrationErrorAndText(t *testing.T) {
	t.Parallel()

	const migrationURI = "otpauth-migration://offline?data=abc123"

	matrix, err := qrcode.NewQRCodeWriter().
		Encode(migrationURI, gozxing.BarcodeFormat_QR_CODE, 256, 256, nil)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, matrix); err != nil {
		t.Fatal(err)
	}

	if _, err := otpauth.DecodeQRImage(buf.Bytes()); !errors.Is(err, otpauth.ErrMigrationURI) {
		t.Fatalf("got err=%v, want ErrMigrationURI", err)
	}

	text, err := otpauth.DecodeQRText(buf.Bytes())
	if err != nil || text != migrationURI {
		t.Fatalf("DecodeQRText got text=%q err=%v, want %q", text, err, migrationURI)
	}
}

func TestEncodeAndRenderTerminalQR(t *testing.T) {
	t.Parallel()

	const rawURI = "otpauth://totp/Acme:dave?secret=JBSWY3DPEHPK3PXP&issuer=Acme"

	matrix, err := otpauth.EncodeQRMatrix(rawURI)
	if err != nil {
		t.Fatalf("EncodeQRMatrix: %v", err)
	}

	rendered := otpauth.RenderTerminalQR(matrix)
	if !strings.ContainsAny(rendered, "█▀▄") {
		t.Fatalf("expected QR block characters in rendered output:\n%s", rendered)
	}
}

func TestUnavailableClipboard(t *testing.T) {
	t.Parallel()

	_, err := otpauth.ReadClipboard(t.Context(), func() error {
		return errors.New("no clipboard")
	})
	if !errors.Is(err, otpauth.ErrClipboardInit) {
		t.Fatalf("got %v, want ErrClipboardInit", err)
	}
}

func TestDecodeQRText_RejectsOversizedAndMalformedImage(t *testing.T) {
	t.Parallel()

	// Build a minimal PNG IHDR chunk claiming 10000x10000 dimensions.
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")

	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], 10000)
	binary.BigEndian.PutUint32(ihdr[4:8], 10000)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // RGB

	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(ihdr)))
	buf.Write(lenBuf[:])

	chunk := append([]byte("IHDR"), ihdr[:]...)
	buf.Write(chunk)

	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], crc32.ChecksumIEEE(chunk))
	buf.Write(crcBuf[:])

	if _, err := otpauth.DecodeQRText(buf.Bytes()); !errors.Is(err, otpauth.ErrImageTooLarge) {
		t.Fatalf("oversized PNG: got %v, want ErrImageTooLarge", err)
	}

	// Truncated PNG payload must fail cleanly with ErrDecodeImage.
	if _, err := otpauth.DecodeQRText([]byte("\x89PNG\r\n\x1a\n\x00\x00")); !errors.Is(
		err,
		otpauth.ErrDecodeImage,
	) {
		t.Fatalf("truncated PNG: got %v, want ErrDecodeImage", err)
	}
}

func TestParseURI_MultiType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		uri         string
		wantType    account.Type
		wantPIN     string
		wantCounter uint64
		wantDigits  int
	}{
		{
			name:        "hotp with counter",
			uri:         "otpauth://hotp/GitHub:alice?secret=JBSWY3DPEHPK3PXP&counter=42&digits=6",
			wantType:    account.TypeHOTP,
			wantCounter: 42,
			wantDigits:  6,
		},
		{
			name:     "Steam issuer with numeric TOTP",
			uri:      "otpauth://totp/Steam:alice?secret=JBSWY3DPEHPK3PXP&issuer=Steam",
			wantType: account.TypeTOTP,
		},
		{
			name:       "steam scheme",
			uri:        "otpauth://steam/Steam:gaben?secret=JBSWY3DPEHPK3PXP&digits=5",
			wantType:   account.TypeSteam,
			wantDigits: 5,
		},
		{
			name:     "steam via totp encoder",
			uri:      "otpauth://totp/Steam:gaben?secret=JBSWY3DPEHPK3PXP&encoder=steam",
			wantType: account.TypeSteam,
		},
		{
			name:     "yandex yaotp",
			uri:      "otpauth://yaotp/Yandex:user?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY&pin=5678",
			wantType: account.TypeYandex,
			wantPIN:  "5678",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := otpauth.ParseURI(tc.uri)
			if err != nil {
				t.Fatalf("ParseURI() unexpected error: %v", err)
			}

			if got.Type != tc.wantType {
				t.Errorf("Type = %q, want %q", got.Type, tc.wantType)
			}

			if got.Counter != tc.wantCounter {
				t.Errorf("Counter = %d, want %d", got.Counter, tc.wantCounter)
			}

			if got.PIN != tc.wantPIN {
				t.Errorf("PIN = %q, want %q", got.PIN, tc.wantPIN)
			}

			if tc.wantDigits != 0 && got.Digits != tc.wantDigits {
				t.Errorf("Digits = %d, want %d", got.Digits, tc.wantDigits)
			}

			if err := got.Normalize(); err != nil {
				t.Fatalf("Normalize() unexpected error: %v", err)
			}

			formatted := otpauth.FormatURI(got)

			reparsed, err := otpauth.ParseURI(formatted)
			if err != nil {
				t.Fatalf("round-trip ParseURI(%q) failed: %v", formatted, err)
			}

			if reparsed.Type != tc.wantType {
				t.Errorf("round-trip Type = %q, want %q", reparsed.Type, tc.wantType)
			}
		})
	}
}

func TestParseURI_HOTPCounterRequired(t *testing.T) {
	t.Parallel()

	_, err := otpauth.ParseURI("otpauth://hotp/Bank:ops?secret=JBSWY3DPEHPK3PXP")
	if !errors.Is(err, otpauth.ErrMissingCounter) {
		t.Fatalf("expected ErrMissingCounter, got %v", err)
	}

	got, err := otpauth.ParseURI("otpauth://hotp/Bank:ops?secret=JBSWY3DPEHPK3PXP&counter=0")
	if err != nil {
		t.Fatalf("unexpected error for counter=0: %v", err)
	}

	if got.Counter != 0 {
		t.Fatalf("Counter = %d, want 0", got.Counter)
	}
}

func TestParseURI_ErrorRedaction(t *testing.T) {
	t.Parallel()

	const canaryURI = "otpauth://bogus/SecretService:alice?secret=CANARYSECRETBASE32&issuer=SecretService"

	_, err := otpauth.ParseURI(canaryURI)
	if err == nil {
		t.Fatal("expected error for unsupported bogus URI")
	}

	if strings.Contains(err.Error(), "CANARYSECRETBASE32") ||
		strings.Contains(err.Error(), "otpauth://") {
		t.Fatalf("ParseURI leaked secret or URI in error: %v", err)
	}
}
