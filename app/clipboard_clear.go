package app

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/vault"
)

const (
	clearClipboardCmdName  = "__clear-clipboard"
	maxClipboardClearBytes = 256
)

var scheduleClipboardClear = defaultScheduleClipboardClear

func scheduleClearOrWarn(w io.Writer, code string, delay time.Duration) {
	if err := scheduleClipboardClear(code, delay); err != nil {
		fmt.Fprintf(w, "warning: could not schedule clipboard clear: %v\n", err)
	}
}

func newClearClipboardCmd() *cli.Command {
	return &cli.Command{
		Name:   clearClipboardCmdName,
		Hidden: true,
		Flags: []cli.Flag{
			&cli.DurationFlag{
				Name: "delay",
			},
		},
		Action: clearClipboardAction,
	}
}

func clearClipboardAction(ctx context.Context, cmd *cli.Command) error {
	delay := cmd.Duration("delay")
	if delay <= 0 {
		return nil
	}

	var r io.Reader = os.Stdin
	if root := cmd.Root(); root != nil && root.Reader != nil {
		r = root.Reader
	}

	data, err := io.ReadAll(io.LimitReader(r, maxClipboardClearBytes))
	if err != nil {
		return fmt.Errorf("read expected clipboard value: %w", err)
	}

	code := strings.TrimSpace(string(data))
	clear(data)

	if code == "" {
		return nil
	}

	if err := sleepFunc(ctx, delay); err != nil {
		return err
	}

	//nolint:contextcheck // Platform clipboard helpers manage their own timeouts.
	if readPlatformClipboard() == code {
		//nolint:contextcheck // Platform clipboard helpers manage their own timeouts.
		return writePlatformClipboard("")
	}

	return nil
}

// defaultScheduleClipboardClear spawns a detached copy of fob to clear the
// clipboard after delay if it still holds code. The code is passed over stdin
// (never argv) and secret environment variables are stripped.
func defaultScheduleClipboardClear(code string, delay time.Duration) error {
	if code == "" || delay <= 0 {
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable for clipboard clear: %w", err)
	}

	cmd := exec.Command(exe, clearClipboardCmdName, "--delay", delay.String())
	cmd.Env = vault.EnvWithoutSecrets(os.Environ())
	cmd.Stdout = nil
	cmd.Stderr = nil

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("open stdin pipe for clipboard clear: %w", err)
	}

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return fmt.Errorf("start clipboard clearer: %w", err)
	}

	_, writeErr := io.WriteString(stdin, code)
	closeErr := stdin.Close()

	if writeErr != nil || closeErr != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()

		return fmt.Errorf("send code to clipboard clearer: %w", cmp.Or(writeErr, closeErr))
	}

	_ = cmd.Process.Release()

	return nil
}
