package apperr

import "errors"

type exitError struct {
	err  error
	code int
}

func (e exitError) Error() string { return e.err.Error() }
func (e exitError) Unwrap() error { return e.err }

// WithExitCode attaches a non-zero process exit code to err.
func WithExitCode(code int, err error) error {
	return exitError{code: code, err: err}
}

// ExitCodeOf returns the error's exit code if one was attached, otherwise 1.
func ExitCodeOf(err error) int {
	if ee, ok := errors.AsType[exitError](err); ok && ee.code > 0 {
		return ee.code
	}

	return 1
}
