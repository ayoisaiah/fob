package otpauth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // Register the GIF decoder for QR image files.
	_ "image/jpeg" // Register the JPEG decoder for QR image files.
	_ "image/png"  // Register the PNG decoder for clipboard and QR image files.
	"net/url"
	"strconv"
	"strings"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"golang.design/x/clipboard"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
)

const (
	maxQRImageDim    = 8192
	maxQRImagePixels = 16 * 1024 * 1024 // 16 megapixels (~64 MiB RGBA)
)

var (
	ErrClipboardInit  = errors.New("clipboard unavailable")
	ErrClipboardEmpty = errors.New("clipboard is empty or does not contain a valid QR code/URI")
	ErrDecodeImage    = errors.New("failed to decode image")
	ErrImageTooLarge  = errors.New("image dimensions exceed maximum supported size")
	ErrScanImage      = errors.New("failed to convert image for scanning")
	ErrNoQRFound      = errors.New("no readable QR code found in image")
	ErrInvalidURI     = errors.New("invalid URI")
	ErrInvalidScheme  = errors.New("invalid scheme: must be otpauth://")
	ErrMigrationURI   = errors.New(
		"Google Authenticator migration QR code detected; use 'fob import' instead",
	)
	ErrMissingSecret   = errors.New("missing secret in QR code")
	ErrMissingCounter  = errors.New("missing counter for HOTP account")
	ErrParseInt        = errors.New("failed to parse integer parameter")
	ErrUnsupportedType = errors.New(
		"unsupported OTP type (supported: totp, hotp, steam, yandex)",
	)
)

// ReadClipboard attempts to read a QR code image or otpauth:// URI from the clipboard.
func ReadClipboard(ctx context.Context, initClipboard func() error) (*account.Entry, error) {
	if err := initClipboard(); err != nil {
		return nil, ErrClipboardInit
	}

	for _, format := range []clipboard.Format{clipboard.FmtImage, clipboard.FmtText} {
		data, err := clipboard.Read(ctx, format)
		if err != nil && !errors.Is(err, clipboard.ErrNoData) &&
			!errors.Is(err, clipboard.ErrUnsupported) {
			return nil, fmt.Errorf("%w: %w", ErrClipboardInit, err)
		}

		if len(data) > 0 {
			return parseClipboardData(data, format)
		}
	}

	return nil, ErrClipboardEmpty
}

func parseClipboardData(data []byte, format clipboard.Format) (*account.Entry, error) {
	var text string

	if format == clipboard.FmtImage {
		decoded, err := DecodeQRText(data)
		if err != nil {
			// Clipboard images are unsolicited. Only explicit file inputs report scan errors.
			return nil, ErrClipboardEmpty
		}

		text = decoded
	} else {
		text = strings.TrimSpace(string(data))
	}

	if strings.HasPrefix(text, "otpauth-migration://") {
		return nil, ErrMigrationURI
	}

	if !strings.HasPrefix(text, "otpauth://") {
		return nil, ErrClipboardEmpty
	}

	return ParseURI(text)
}

// IsImageData reports whether data begins with a supported image header (PNG, JPEG, or GIF).
func IsImageData(data []byte) bool {
	_, _, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil
}

// DecodeQRText decodes a PNG, JPEG, or GIF image containing a QR code and returns its raw text payload.
func DecodeQRText(data []byte) (string, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrDecodeImage, err)
	}

	if cfg.Width <= 0 || cfg.Height <= 0 ||
		cfg.Width > maxQRImageDim || cfg.Height > maxQRImageDim ||
		int64(cfg.Width)*int64(cfg.Height) > maxQRImagePixels {
		return "", fmt.Errorf("%w: %w", ErrDecodeImage, ErrImageTooLarge)
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrDecodeImage, err)
	}

	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrScanImage, err)
	}

	hints := map[gozxing.DecodeHintType]any{
		gozxing.DecodeHintType_TRY_HARDER: true,
	}

	result, err := qrcode.NewQRCodeReader().Decode(bmp, hints)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNoQRFound, err)
	}

	return strings.TrimSpace(result.String()), nil
}

// DecodeQRImage decodes image bytes containing a QR code into an account entry.
func DecodeQRImage(data []byte) (*account.Entry, error) {
	text, err := DecodeQRText(data)
	if err != nil {
		return nil, err
	}

	if strings.HasPrefix(text, "otpauth-migration://") {
		return nil, ErrMigrationURI
	}

	return ParseURI(text)
}

// EncodeQRMatrix encodes content as a 1:1 QR code bit matrix.
func EncodeQRMatrix(content string) (*gozxing.BitMatrix, error) {
	hints := map[gozxing.EncodeHintType]any{
		gozxing.EncodeHintType_MARGIN: 2,
	}

	matrix, err := qrcode.NewQRCodeWriter().Encode(
		content,
		gozxing.BarcodeFormat_QR_CODE,
		0,
		0,
		hints,
	)
	if err != nil {
		return nil, fmt.Errorf("encode QR code: %w", err)
	}

	return matrix, nil
}

// RenderTerminalQR renders a QR bit matrix using Unicode half-block characters
// (dark modules use foreground pixels, light modules use background pixels).
func RenderTerminalQR(matrix *gozxing.BitMatrix) string {
	w := matrix.GetWidth()
	h := matrix.GetHeight()

	var b strings.Builder

	for y := 0; y < h; y += 2 {
		for x := range w {
			top := matrix.Get(x, y)
			bottom := y+1 < h && matrix.Get(x, y+1)

			switch {
			case top && bottom:
				b.WriteRune('█')
			case top:
				b.WriteRune('▀')
			case bottom:
				b.WriteRune('▄')
			default:
				b.WriteRune(' ')
			}
		}

		b.WriteByte('\n')
	}

	return b.String()
}

// ParseURI parses an otpauth:// URI into an account entry.
// Supported hosts: totp, hotp, steam, and yaotp/yandex.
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

	for _, key := range []string{
		"secret",
		"issuer",
		"algorithm",
		"digits",
		"period",
		"counter",
		"pin",
		"encoder",
	} {
		if len(q[key]) > 1 {
			return nil, ErrInvalidURI
		}
	}

	entryType, err := account.ParseType(u.Host)
	if err != nil {
		return nil, ErrUnsupportedType
	}

	ret := &account.Entry{
		Type: entryType,
	}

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

	if ret.Type == account.TypeTOTP &&
		strings.EqualFold(q.Get("encoder"), "steam") {
		ret.Type = account.TypeSteam
	}

	if pin := strings.TrimSpace(q.Get("pin")); pin != "" {
		ret.PIN = pin
	}

	if err := parseURIParams(ret, q); err != nil {
		return nil, err
	}

	return ret, nil
}

func parseURIParams(ret *account.Entry, q url.Values) error {
	if algo := q.Get("algorithm"); algo != "" {
		var err error

		ret.Algorithm, err = account.ParseAlgorithm(algo)
		if err != nil {
			return err
		}
	}

	s := account.SchemeFor(ret.Type)

	if d := q.Get("digits"); q.Has("digits") {
		digits, err := strconv.Atoi(d)
		if err != nil {
			return ErrParseInt
		}

		if err := s.ValidateDigits(digits); err != nil {
			return err
		}

		ret.Digits = digits
	}

	if p := q.Get("period"); q.Has("period") && s.TimeBased {
		period, err := strconv.Atoi(p)
		if err != nil {
			return ErrParseInt
		}

		if period <= 0 {
			return otp.ErrInvalidPeriod
		}

		ret.Period = period
	}

	if !s.TimeBased {
		if !q.Has("counter") {
			return ErrMissingCounter
		}

		counter, err := strconv.ParseUint(q.Get("counter"), 10, 64)
		if err != nil {
			return ErrParseInt
		}

		ret.Counter = counter
	}

	return nil
}

// FormatURI builds an otpauth:// URI for a single normalized entry.
func FormatURI(entry *account.Entry) string {
	label := entry.Issuer + ":" + entry.Account

	typ := entry.EffectiveType()

	host := string(typ)
	if typ == account.TypeYandex {
		host = "yaotp"
	}

	q := url.Values{}
	q.Set("secret", entry.Secret)
	q.Set("issuer", entry.Issuer)
	q.Set("algorithm", string(entry.Algorithm))
	q.Set("digits", strconv.Itoa(entry.Digits))

	switch typ {
	case account.TypeHOTP:
		q.Set("counter", strconv.FormatUint(entry.Counter, 10))
	case account.TypeYandex:
		q.Set("period", strconv.Itoa(entry.Period))

		if entry.PIN != "" {
			q.Set("pin", entry.PIN)
		}
	case account.TypeTOTP, account.TypeSteam:
		q.Set("period", strconv.Itoa(entry.Period))
	}

	u := url.URL{
		Scheme:   "otpauth",
		Host:     host,
		Path:     "/" + label,
		RawQuery: q.Encode(),
	}

	return u.String()
}
