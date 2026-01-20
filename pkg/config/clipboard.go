package config

import (
	"bytes"
	"errors"
	"image"
	"net/url"
	"strconv"
	"strings"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/urfave/cli/v3"
	"golang.design/x/clipboard"
)

var (
	errClipboardInit = &apperr.Error{
		Message: "clipboard unavailable",
	}

	errClipboardEmpty = &apperr.Error{
		Message: "clipboard is empty or does not contain a valid QR code/URI",
	}

	errDecodeImage = &apperr.Error{
		Message: "failed to decode clipboard image",
	}

	errScanImage = &apperr.Error{
		Message: "failed to convert image for scanning",
	}

	errNoQRFound = &apperr.Error{
		Message: "no readable QR code found in image",
	}

	errInvalidURI = &apperr.Error{
		Message: "invalid URI",
	}

	errInvalidScheme = &apperr.Error{
		Message: "invalid scheme: must be otpauth://",
	}

	errMissingSecret = &apperr.Error{Message: "missing secret in QR code"}

	errParseInt = &apperr.Error{
		Message: "failed to parse integer parameter",
	}
)

func WithClipBoardConfig(cmd *cli.Command) Option {
	return func(c *Config) error {
		if cmd.Args().Len() > 0 {
			return nil
		}

		newOpts, err := readQR()
		if !errors.Is(err, errClipboardEmpty) {
			return err
		}

		// Nothng relevant in the clipboard
		if newOpts == nil {
			return nil
		}

		if newOpts.Issuer != "" {
			c.New.Issuer = newOpts.Issuer
		}

		if newOpts.Account != "" {
			c.New.Account = newOpts.Account
		}

		if newOpts.Type != "" {
			c.New.Type = newOpts.Type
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

		if newOpts.Counter != 0 {
			c.New.Counter = newOpts.Counter
		}

		if newOpts.Algorithm != "" {
			c.New.Algorithm = newOpts.Algorithm
		}

		return nil
	}
}

// readQR attempts to read an image or text from the clipboard and parse it.
func readQR() (*NewOpts, error) {
	if err := clipboard.Init(); err != nil {
		return nil, errClipboardInit.Wrap(err)
	}

	// Try reading image (QR code)
	imgBytes := clipboard.Read(clipboard.FmtImage)
	if len(imgBytes) > 0 {
		return decodeQRImage(imgBytes)
	}

	// Try reading text (Raw otpauth:// URI)
	textBytes := clipboard.Read(clipboard.FmtText)
	if len(textBytes) > 0 {
		text := string(textBytes)

		if strings.HasPrefix(text, "otpauth://") {
			return parseOTPUri(text)
		}
	}

	return nil, errClipboardEmpty
}

// decodeQRImage decodes PNG bytes -> Image -> String
func decodeQRImage(data []byte) (*NewOpts, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errDecodeImage.Wrap(err)
	}

	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, errScanImage.Wrap(err)
	}

	reader := qrcode.NewQRCodeReader()
	result, err := reader.Decode(bmp, nil)
	if err != nil {
		return nil, errNoQRFound.Wrap(err)
	}

	return parseOTPUri(result.String())
}

// parseOTPUri converts a standard OTP URI into our struct
// Format: otpauth://type/label?parameters
func parseOTPUri(uriString string) (*NewOpts, error) {
	u, err := url.Parse(uriString)
	if err != nil {
		return nil, errInvalidURI.Wrap(err)
	}

	if u.Scheme != "otpauth" {
		return nil, errInvalidScheme.WithCtx(u.Scheme)
	}

	ret := &NewOpts{}
	q := u.Query()

	t, err := parseType(u.Host) // "totp" or "hotp"
	if err != nil {
		return nil, err
	}
	ret.Type = t

	// Path often comes as "/Name:Account" or "/Account"
	path := strings.TrimPrefix(u.Path, "/")
	if before, after, found := strings.Cut(path, ":"); found {
		ret.Issuer = strings.TrimSpace(before)
		ret.Account = strings.TrimSpace(after)
	} else {
		ret.Account = path
	}

	ret.Secret = q.Get("secret")
	if ret.Secret == "" {
		return nil, errMissingSecret
	}

	// Issuer might be in query params, overriding the label
	if iss := q.Get("issuer"); iss != "" {
		ret.Issuer = iss
	}

	if algo := q.Get("algorithm"); algo != "" {
		ret.Algorithm, err = parseAlgorithm(algo)
		if err != nil {
			return nil, err
		}
	}

	if d := q.Get("digits"); d != "" {
		ret.Digits, err = strconv.Atoi(d)
		if err != nil {
			return nil, errParseInt.WithCtx("digits").Wrap(err)
		}
	}

	if p := q.Get("period"); p != "" {
		ret.Period, err = strconv.Atoi(p)
		if err != nil {
			return nil, errParseInt.WithCtx("period").Wrap(err)
		}
	}

	if c := q.Get("counter"); c != "" {
		ret.Counter, err = strconv.Atoi(c)
		if err != nil {
			return nil, errParseInt.WithCtx("counter").Wrap(err)
		}
	}

	return ret, nil
}
