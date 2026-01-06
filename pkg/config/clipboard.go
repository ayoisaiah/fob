package config

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"net/url"
	"strconv"
	"strings"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/urfave/cli/v3"
	"golang.design/x/clipboard"
)

func WithClipBoardConfig(cmd *cli.Command) Option {
	return func(c *Config) error {
		if cmd.Args().Len() > 0 {
			return nil
		}

		opts, err := readQR()
		if err != nil {
			return err
		}

		c.New = opts

		return nil
	}
}

// ReadQR attempts to read an image or text from the clipboard and parse it.
func readQR() (*NewOpts, error) {
	if err := clipboard.Init(); err != nil {
		return nil, fmt.Errorf("clipboard unavailable: %w", err)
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

	// TODO: don't return an error for empty clipboard
	return nil, errors.New(
		"clipboard is empty or does not contain a valid QR code/URI",
	)
}

// decodeQRImage decodes PNG bytes -> Image -> String
func decodeQRImage(data []byte) (*NewOpts, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode clipboard image: %w", err)
	}

	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, fmt.Errorf("failed to convert image for scanning: %w", err)
	}

	reader := qrcode.NewQRCodeReader()
	result, err := reader.Decode(bmp, nil)
	if err != nil {
		return nil, errors.New("no readable QR code found in image")
	}

	return parseOTPUri(result.String())
}

// parseOTPUri converts a standard OTP URI into our struct
// Format: otpauth://type/label?parameters
func parseOTPUri(uriString string) (*NewOpts, error) {
	u, err := url.Parse(uriString)
	if err != nil {
		return nil, fmt.Errorf("invalid URI: %w", err)
	}

	fmt.Println(u.String())

	if u.Scheme != "otpauth" {
		return nil, errors.New("invalid scheme: must be otpauth://")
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
		ret.Name = strings.TrimSpace(before)
		ret.Account = strings.TrimSpace(after)
	} else {
		ret.Account = path
	}

	ret.Secret = q.Get("secret")
	if ret.Secret == "" {
		return nil, errors.New("missing secret in QR code")
	}

	// Issuer might be in query params, overriding the label
	if iss := q.Get("issuer"); iss != "" {
		ret.Name = iss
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
			return nil, err
		}
	}

	if p := q.Get("period"); p != "" {
		ret.Period, err = strconv.Atoi(p)
		if err != nil {
			return nil, err
		}
	}

	if c := q.Get("counter"); c != "" {
		ret.Counter, err = strconv.Atoi(c)
		if err != nil {
			return nil, err
		}
	}

	return ret, nil
}
