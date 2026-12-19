package otpauth_test

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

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
				got.Secret != "JBSWY3DPEHPK3PXP" || got.Algorithm != account.AlgoSHA256 ||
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

	if entry.Issuer != "Acme" || entry.Account != "bob" || entry.Secret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("unexpected QR entry: %+v", entry)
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
