//go:build !(linux || freebsd || openbsd || netbsd)

package app

import (
	"context"

	"golang.design/x/clipboard"
)

func writePlatformClipboard(text string) error {
	if err := clipboard.Init(); err != nil {
		return errClipboardWrite.Wrap(err)
	}

	if _, err := clipboard.Write(
		context.Background(),
		clipboard.FmtText,
		[]byte(text),
	); err != nil {
		return errClipboardWrite.Wrap(err)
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
