//go:build !(linux || freebsd || openbsd || netbsd)

package app

import (
	"context"
	"fmt"

	"golang.design/x/clipboard"
)

func writePlatformClipboard(text string) error {
	if err := clipboard.Init(); err != nil {
		return fmt.Errorf("%w: %w", errClipboardWrite, err)
	}

	if _, err := clipboard.Write(
		context.Background(),
		clipboard.FmtText,
		[]byte(text),
	); err != nil {
		return fmt.Errorf("%w: %w", errClipboardWrite, err)
	}

	return nil
}

func readPlatformClipboard() string {
	data, err := clipboard.Read(context.Background(), clipboard.FmtText)
	if err != nil {
		return ""
	}

	return string(data)
}
