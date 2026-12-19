//go:build linux || freebsd || openbsd || netbsd

package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.design/x/clipboard"
)

const clipboardCmdTimeout = 2 * time.Second

type clipCmd struct {
	name string
	args []string
}

var (
	clipLookPath = exec.LookPath
	clipRunWrite = func(ctx context.Context, name string, args []string, input string) error {
		cmd := exec.CommandContext(ctx, name, args...)
		// Clear FOB_PASS so backgrounded clipboard helpers (e.g. wl-copy) do not retain it.
		cmd.Env = envWithoutKey(os.Environ(), "FOB_PASS")
		if input != "" {
			cmd.Stdin = strings.NewReader(input)
		}

		// Leave Stdout and Stderr nil so backgrounded helpers (such as wl-copy)
		// cannot hold open pipes and block cmd.Run().
		return cmd.Run()
	}
	clipRunRead = func(ctx context.Context, name string, args []string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).Output()
	}
)

func envWithoutKey(env []string, key string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env))

	for _, kv := range env {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}

	return out
}

func waylandWriteCmds(text string) []clipCmd {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil
	}

	if text == "" {
		return []clipCmd{{name: "wl-copy", args: []string{"--clear"}}}
	}

	return []clipCmd{{name: "wl-copy"}}
}

func x11WriteCmds() []clipCmd {
	if os.Getenv("DISPLAY") == "" {
		return nil
	}

	return []clipCmd{
		{name: "xclip", args: []string{"-selection", "clipboard"}},
		{name: "xsel", args: []string{"--clipboard", "--input"}},
	}
}

func waylandReadCmds() []clipCmd {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil
	}

	return []clipCmd{{name: "wl-paste", args: []string{"--no-newline"}}}
}

func x11ReadCmds() []clipCmd {
	if os.Getenv("DISPLAY") == "" {
		return nil
	}

	return []clipCmd{
		{name: "xclip", args: []string{"-selection", "clipboard", "-out"}},
		{name: "xsel", args: []string{"--clipboard", "--output"}},
	}
}

func tryCLIWrite(cmds []clipCmd, text string) bool {
	for _, c := range cmds {
		if _, err := clipLookPath(c.name); err != nil {
			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), clipboardCmdTimeout)
		err := clipRunWrite(ctx, c.name, c.args, text)

		cancel()

		if err == nil {
			return true
		}
	}

	return false
}

func tryCLIRead(cmds []clipCmd) (string, bool) {
	for _, c := range cmds {
		if _, err := clipLookPath(c.name); err != nil {
			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), clipboardCmdTimeout)
		out, err := clipRunRead(ctx, c.name, c.args)

		cancel()

		if err == nil {
			return string(out), true
		}
	}

	return "", false
}

func writePlatformClipboard(text string) error {
	// Prefer external helpers (wl-copy, xclip, xsel) so copied codes persist after fob exits.
	if tryCLIWrite(waylandWriteCmds(text), text) {
		return nil
	}

	if tryCLIWrite(x11WriteCmds(), text) {
		return nil
	}

	err := clipboard.Init()
	if err == nil {
		var writeErr error

		_, writeErr = clipboard.Write(context.Background(), clipboard.FmtText, []byte(text))
		if writeErr == nil {
			return nil
		}

		err = writeErr
	}

	return fmt.Errorf("%w: %w", errClipboardWrite, err)
}

func readPlatformClipboard() string {
	if s, ok := tryCLIRead(waylandReadCmds()); ok {
		return s
	}

	if clipboard.Init() == nil {
		if data, err := clipboard.Read(context.Background(), clipboard.FmtText); err == nil {
			return string(data)
		}
	}

	if s, ok := tryCLIRead(x11ReadCmds()); ok {
		return s
	}

	return ""
}
