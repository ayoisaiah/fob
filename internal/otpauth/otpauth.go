package otpauth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/png" // Register the clipboard PNG decoder.
	"net/url"
	"strconv"
	"strings"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"golang.design/x/clipboard"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
)

var (
	ErrClipboardInit   = errors.New("clipboard unavailable")
	ErrClipboardEmpty  = errors.New("clipboard is empty or does not contain a valid QR code/URI")
	ErrDecodeImage     = errors.New("failed to decode clipboard image")
	ErrScanImage       = errors.New("failed to convert image for scanning")
	ErrNoQRFound       = errors.New("no readable QR code found in image")
	ErrInvalidURI      = errors.New("invalid URI")
	ErrInvalidScheme   = errors.New("invalid scheme: must be otpauth://")
	ErrMissingSecret   = errors.New("missing secret in QR code")
	ErrParseInt        = errors.New("failed to parse integer parameter")
	ErrUnsupportedType = errors.New("unsupported OTP type (only totp is supported)")
)

// ReadClipboard attempts to read a QR code image or otpauth:// URI from the clipboard.
func ReadClipboard(ctx context.Context, initClipboard func() error) (*account.Entry, error) {
	if err := initClipboard(); err != nil {
		return nil, ErrClipboardInit
	}

	imgBytes, err := clipboard.Read(ctx, clipboard.FmtImage)
	if err != nil && !errors.Is(err, clipboard.ErrNoData) &&
		!errors.Is(err, clipboard.ErrUnsupported) {
		return nil, fmt.Errorf("%w: %w", ErrClipboardInit, err)
	}

	if len(imgBytes) > 0 {
		return DecodeQRImage(imgBytes)
	}

	textBytes, err := clipboard.Read(ctx, clipboard.FmtText)
	if err != nil && !errors.Is(err, clipboard.ErrNoData) &&
		!errors.Is(err, clipboard.ErrUnsupported) {
		return nil, fmt.Errorf("%w: %w", ErrClipboardInit, err)
	}

	if len(textBytes) > 0 {
		text := strings.TrimSpace(string(textBytes))
		if strings.HasPrefix(text, "otpauth://") {
			return ParseURI(text)
		}
	}

	return nil, ErrClipboardEmpty
}

// DecodeQRImage decodes PNG image bytes containing a QR code into an account entry.
func DecodeQRImage(data []byte) (*account.Entry, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDecodeImage, err)
	}

	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrScanImage, err)
	}

	result, err := qrcode.NewQRCodeReader().Decode(bmp, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoQRFound, err)
	}

	return ParseURI(result.String())
}

// ParseURI parses an otpauth://totp/ URI into an account entry.
// Returned errors intentionally omit the URI and secret.
func ParseURI(uriString string) (*account.Entry, error) {
	u, err := url.Parse(strings.TrimSpace(uriString))
	if err != nil {
		return nil, ErrInvalidURI
	}

	if u.Scheme != "otpauth" {
		return nil, ErrInvalidScheme
	}

	if u.Host == "" || u.Host != u.Hostname() || u.Path == "" {
		return nil, ErrInvalidURI
	}

	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || u.User != nil || u.Fragment != "" {
		return nil, ErrInvalidURI
	}

	for _, key := range []string{"secret", "issuer", "algorithm", "digits", "period"} {
		if len(q[key]) > 1 {
			return nil, ErrInvalidURI
		}
	}

	if !strings.EqualFold(u.Host, "totp") {
		return nil, ErrUnsupportedType
	}

	ret := &account.Entry{}

	path := strings.TrimPrefix(u.Path, "/")
	if before, after, found := strings.Cut(path, ":"); found {
		ret.Issuer = strings.TrimSpace(before)
		ret.Account = strings.TrimSpace(after)
	} else {
		ret.Account = strings.TrimSpace(path)
	}

	ret.Secret = q.Get("secret")
	if ret.Secret == "" {
		return nil, ErrMissingSecret
	}

	if iss := strings.TrimSpace(q.Get("issuer")); iss != "" {
		ret.Issuer = iss
	}

	if algo := q.Get("algorithm"); algo != "" {
		ret.Algorithm, err = account.ParseAlgorithm(algo)
		if err != nil {
			return nil, err
		}
	}

	if d := q.Get("digits"); q.Has("digits") {
		ret.Digits, err = strconv.Atoi(d)
		if err != nil {
			return nil, ErrParseInt
		}

		if ret.Digits < otp.MinDigits || ret.Digits > otp.MaxDigits {
			return nil, otp.ErrInvalidDigits
		}
	}

	if p := q.Get("period"); q.Has("period") {
		ret.Period, err = strconv.Atoi(p)
		if err != nil {
			return nil, ErrParseInt
		}

		if ret.Period <= 0 {
			return nil, otp.ErrInvalidPeriod
		}
	}

	return ret, nil
}

// FormatURI builds a standard otpauth://totp/ URI for a single normalized entry.
func FormatURI(entry *account.Entry) string {
	label := entry.Issuer + ":" + entry.Account

	q := url.Values{}
	q.Set("secret", entry.Secret)
	q.Set("issuer", entry.Issuer)
	q.Set("algorithm", string(entry.Algorithm))
	q.Set("digits", strconv.Itoa(entry.Digits))
	q.Set("period", strconv.Itoa(entry.Period))

	u := url.URL{
		Scheme:   "otpauth",
		Host:     "totp",
		Path:     "/" + label,
		RawQuery: q.Encode(),
	}

	return u.String()
}
