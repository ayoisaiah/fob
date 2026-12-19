package otpauth_test

import (
	"bytes"
	"context"
	"errors"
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
			uri:     "otpauth://hotp/GitHub:alice?secret=JBSWY3DPEHPK3PXP",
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

	_, err := otpauth.ReadClipboard(context.Background(), func() error {
		return errors.New("no clipboard")
	})
	if !errors.Is(err, otpauth.ErrClipboardInit) {
		t.Fatalf("got %v, want ErrClipboardInit", err)
	}
}
