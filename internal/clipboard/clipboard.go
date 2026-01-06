package clipboard

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/png" // Register PNG decoder for clipboard images
	"net/url"
	"strings"

	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"golang.design/x/clipboard"
)

// OTPUri holds the parsed data from a QR code.
type OTPUri struct {
	Type      config.OTPType
	Issuer    string
	Account   string
	Secret    string
	Algorithm config.Algorithm
	Digits    int
	Period    int
	Counter   int
}

// ReadQR attempts to read an image or text from the clipboard and parse it.
func ReadQR() (*OTPUri, error) {
	// 1. Initialize Clipboard
	if err := clipboard.Init(); err != nil {
		return nil, fmt.Errorf("clipboard unavailable: %w", err)
	}

	// 2. Try Reading Image (QR Code)
	// The clipboard library returns PNG-encoded bytes for FmtImage.
	imgBytes := clipboard.Read(clipboard.FmtImage)
	if len(imgBytes) > 0 {
		return decodeQRImage(imgBytes)
	}

	// 3. Fallback: Try Reading Text (Raw otpauth:// URI)
	textBytes := clipboard.Read(clipboard.FmtText)
	if len(textBytes) > 0 {
		text := string(textBytes)
		if strings.HasPrefix(text, "otpauth://") {
			return parseOTPUri(text)
		}
	}

	return nil, errors.New(
		"clipboard is empty or does not contain a valid QR code/URI",
	)
}

// decodeQRImage decodes PNG bytes -> Image -> String
func decodeQRImage(data []byte) (*OTPUri, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode clipboard image: %w", err)
	}

	// Prepare ZXing bitmap
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, fmt.Errorf("failed to convert image for scanning: %w", err)
	}

	// Decode QR
	reader := qrcode.NewQRCodeReader()
	result, err := reader.Decode(bmp, nil)
	if err != nil {
		return nil, errors.New("no readable QR code found in image")
	}

	return parseOTPUri(result.String())
}

// parseOTPUri converts a standard OTP URI into our struct
// Format: otpauth://type/label?parameters
func parseOTPUri(uriString string) (*OTPUri, error) {
	u, err := url.Parse(uriString)
	if err != nil {
		return nil, fmt.Errorf("invalid URI: %w", err)
	}

	fmt.Println(u.String())

	if u.Scheme != "otpauth" {
		return nil, errors.New("invalid scheme: must be otpauth://")
	}

	ret := &OTPUri{}
	// q := u.Query()

	// // 1. Type
	// t, err := vault.ParseType(u.Host) // "totp" or "hotp"
	// if err != nil {
	// 	return nil, err
	// }
	// ret.Type = t
	//
	// // 2. Label (Issuer:Account)
	// // Path often comes as "/Issuer:Account" or "/Account"
	// path := strings.TrimPrefix(u.Path, "/")
	// if before, after, found := strings.Cut(path, ":"); found {
	// 	ret.Issuer = strings.TrimSpace(before)
	// 	ret.Account = strings.TrimSpace(after)
	// } else {
	// 	ret.Account = path
	// }
	//
	// // 3. Parameters
	// ret.Secret = q.Get("secret")
	// if ret.Secret == "" {
	// 	return nil, errors.New("missing secret in QR code")
	// }
	//
	// // Issuer might be in query params, overriding the label
	// if iss := q.Get("issuer"); iss != "" {
	// 	ret.Issuer = iss
	// }
	//
	// // Algorithm
	// if algo := q.Get("algorithm"); algo != "" {
	// 	ret.Algorithm, _ = vault.ParseAlgorithm(algo)
	// } else {
	// 	ret.Algorithm = config.AlgoSHA1 // Default
	// }
	//
	// // Digits
	// if d := q.Get("digits"); d != "" {
	// 	ret.Digits, _ = strconv.Atoi(d)
	// } else {
	// 	ret.Digits = 6
	// }
	//
	// // Period
	// if p := q.Get("period"); p != "" {
	// 	ret.Period, _ = strconv.Atoi(p)
	// } else {
	// 	ret.Period = 30
	// }
	//
	// // Counter (for HOTP)
	// if c := q.Get("counter"); c != "" {
	// 	ret.Counter, _ = strconv.Atoi(c)
	// }

	return ret, nil
}
