//go:build darwin || linux

package vault

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	defaultKeychainTimeout   = 30 * time.Second
	defaultKeychainWaitDelay = 2 * time.Second
	defaultKeychainSlowDelay = 2 * time.Second
	keychainSlowMessage      = "Waiting for the system keychain. Use --password to skip it.\n"
)

type cmdRunner struct {
	warn      io.Writer
	timeout   time.Duration
	waitDelay time.Duration
	slowDelay time.Duration
}

func defaultCmdRunner() cmdRunner {
	return cmdRunner{
		timeout:   defaultKeychainTimeout,
		waitDelay: defaultKeychainWaitDelay,
		slowDelay: defaultKeychainSlowDelay,
		warn:      os.Stderr,
	}
}

func (r cmdRunner) run(bin, stdin string, args ...string) (stdout, stderr []byte, err error) {
	timeout := r.timeout
	if timeout <= 0 {
		timeout = defaultKeychainTimeout
	}

	waitDelay := r.waitDelay
	if waitDelay <= 0 {
		waitDelay = defaultKeychainWaitDelay
	}

	slowDelay := r.slowDelay
	if slowDelay <= 0 {
		slowDelay = defaultKeychainSlowDelay
	}

	warn := r.warn
	if warn == nil {
		warn = os.Stderr
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if !keychainQuiet.Load() {
		done := make(chan struct{})
		finished := make(chan struct{})
		defer func() {
			close(done)
			<-finished
		}()

		go func() {
			defer close(finished)

			timer := time.NewTimer(slowDelay)
			defer timer.Stop()

			select {
			case <-timer.C:
				if ctx.Err() == nil && !keychainQuiet.Load() {
					_, _ = io.WriteString(warn, keychainSlowMessage)
				}
			case <-done:
			}
		}()
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.WaitDelay = waitDelay
	cmd.Env = EnvWithoutSecrets(os.Environ())

	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	err = cmd.Run()

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return outBuf.Bytes(), errBuf.Bytes(), ErrKeychainTimeout
	}

	return outBuf.Bytes(), errBuf.Bytes(), err
}

func decodeKeychainHex(raw []byte) ([]byte, error) {
	key, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, errors.New("invalid key format in keychain")
	}

	return key, nil
}
