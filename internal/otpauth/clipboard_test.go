//nolint:testpackage // Exercise clipboard parsing without touching the system clipboard.
package otpauth

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"

	"golang.design/x/clipboard"
)

func TestClipboardImageWithoutQR(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatal(err)
	}

	if _, err := DecodeQRImage(buf.Bytes()); !errors.Is(err, ErrNoQRFound) {
		t.Fatalf("explicit file: %v", err)
	}

	if entry, err := parseClipboardData(buf.Bytes(), clipboard.FmtImage); entry != nil ||
		!errors.Is(err, ErrClipboardEmpty) {
		t.Fatalf("unrelated clipboard image: %v", err)
	}
}
