package config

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
	"github.com/urfave/cli/v3"
	"golang.design/x/clipboard"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
)

var (
	errClipboardInit   = errors.New("clipboard unavailable")
	errClipboardEmpty  = errors.New("clipboard is empty or does not contain a valid QR code/URI")
	errDecodeImage     = errors.New("failed to decode clipboard image")
	errScanImage       = errors.New("failed to convert image for scanning")
	errNoQRFound       = errors.New("no readable QR code found in image")
	errInvalidURI      = errors.New("invalid URI")
	errInvalidScheme   = errors.New("invalid scheme: must be otpauth://")
	errMissingSecret   = errors.New("missing secret in QR code")
	errParseInt        = errors.New("failed to parse integer parameter")
	errUnsupportedType = errors.New("unsupported OTP type (only totp is supported)")
)

func WithClipBoardConfig(ctx context.Context, cmd *cli.Command) Option {
	return func(c *Config) error {
		if cmd.Args().Len() > 0 {
			return nil
		}

		newOpts, err := readQR(ctx, clipboard.Init)
		if err != nil {
			if errors.Is(err, errClipboardEmpty) || errors.Is(err, errClipboardInit) {
				return nil
			}

			return err
		}

		if newOpts == nil {
			return nil
		}

		c.ImportedFromClipboard = true

		if newOpts.Issuer != "" {
			c.New.Issuer = newOpts.Issuer
		}

		if newOpts.Account != "" {
			c.New.Account = newOpts.Account
		}

		if newOpts.Secret != "" {
			c.New.Secret = newOpts.Secret
		}

		if newOpts.Digits != 0 {
			c.New.Digits = newOpts.Digits
		}

		if newOpts.Period != 0 {
			c.New.Period = newOpts.Period
		}

		if newOpts.Algorithm != "" {
			c.New.Algorithm = newOpts.Algorithm
		}

		return nil
	}
}

// readQR attempts to read an image or text from the clipboard and parse it.
func readQR(ctx context.Context, initClipboard func() error) (*account.Entry, error) {
	if err := initClipboard(); err != nil {
		return nil, errClipboardInit
	}

	// Try reading image (QR code)
	imgBytes, err := clipboard.Read(ctx, clipboard.FmtImage)
	if err != nil && !errors.Is(err, clipboard.ErrNoData) &&
		!errors.Is(err, clipboard.ErrUnsupported) {
		return nil, fmt.Errorf("%w: %w", errClipboardInit, err)
	}

	if len(imgBytes) > 0 {
		return decodeQRImage(imgBytes)
	}

	// Try reading text (Raw otpauth:// URI)
	textBytes, err := clipboard.Read(ctx, clipboard.FmtText)
	if err != nil && !errors.Is(err, clipboard.ErrNoData) &&
		!errors.Is(err, clipboard.ErrUnsupported) {
		return nil, fmt.Errorf("%w: %w", errClipboardInit, err)
	}

	if len(textBytes) > 0 {
		text := strings.TrimSpace(string(textBytes))

		if strings.HasPrefix(text, "otpauth://") {
			return parseOTPUri(text)
		}
	}

	return nil, errClipboardEmpty
}

// decodeQRImage decodes PNG bytes -> Image -> String.
func decodeQRImage(data []byte) (*account.Entry, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errDecodeImage, err)
	}

	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errScanImage, err)
	}

	reader := qrcode.NewQRCodeReader()

	result, err := reader.Decode(bmp, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNoQRFound, err)
	}

	return parseOTPUri(result.String())
}

// parseOTPUri converts a standard OTP URI into our struct.
// Format: otpauth://totp/label?parameters
func parseOTPUri(uriString string) (*account.Entry, error) {
	u, err := url.Parse(strings.TrimSpace(uriString))
	if err != nil {
		return nil, errInvalidURI
	}

	if u.Scheme != "otpauth" {
		return nil, errInvalidScheme
	}

	if u.Host == "" || u.Host != u.Hostname() || u.Path == "" {
		return nil, errInvalidURI
	}
	// URL and conversion errors can include the full input, including the seed.
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || u.User != nil || u.Fragment != "" {
		return nil, errInvalidURI
	}

	for _, key := range []string{"secret", "issuer", "algorithm", "digits", "period"} {
		if len(q[key]) > 1 {
			return nil, errInvalidURI
		}
	}

	if !strings.EqualFold(u.Host, "totp") {
		return nil, errUnsupportedType
	}

	ret := &account.Entry{}

	// Path often comes as "/Issuer:Account" or "/Account"
	path := strings.TrimPrefix(u.Path, "/")
	if before, after, found := strings.Cut(path, ":"); found {
		ret.Issuer = strings.TrimSpace(before)
		ret.Account = strings.TrimSpace(after)
	} else {
		ret.Account = strings.TrimSpace(path)
	}

	ret.Secret = q.Get("secret")
	if ret.Secret == "" {
		return nil, errMissingSecret
	}

	// Issuer query param overrides the label prefix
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
			return nil, errParseInt
		}

		if ret.Digits < otp.MinDigits || ret.Digits > otp.MaxDigits {
			return nil, otp.ErrInvalidDigits
		}
	}

	if p := q.Get("period"); q.Has("period") {
		ret.Period, err = strconv.Atoi(p)
		if err != nil {
			return nil, errParseInt
		}

		if ret.Period <= 0 {
			return nil, otp.ErrInvalidPeriod
		}
	}

	return ret, nil
}
