package apperr

import (
	"errors"
	"fmt"
)

// Error represents a structured application error with optional cause
// and CLI exit code.
type Error struct {
	Cause    error
	sentinel *Error
	Message  string
	ExitCode int
}

func (e *Error) Error() string {
	if e.Cause == nil {
		return e.Message
	}

	if e.Message == "" {
		return e.Cause.Error()
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

// Unwrap is used to make it work with errors.Is, errors.As.
func (e *Error) Unwrap() error {
	return e.Cause
}

func (e *Error) root() *Error {
	if e.sentinel != nil {
		return e.sentinel
	}

	return e
}

// Is reports whether err was derived from target via Wrap, Fmt, or WithExitCode.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && e.root() == t.root()
}

// Wrap returns a copy of the error with the cause set.
func (e *Error) Wrap(err error) *Error {
	newE := *e
	newE.sentinel = e.root()
	newE.Cause = err

	return &newE
}

// Fmt returns a copy of the error with the message formatted.
func (e *Error) Fmt(str ...any) *Error {
	newE := *e
	newE.sentinel = e.root()
	newE.Message = fmt.Sprintf(e.Message, str...)

	return &newE
}

// WithExitCode returns a copy of the error with a non-zero exit code attached.
func (e *Error) WithExitCode(code int) *Error {
	newE := *e
	newE.sentinel = e.root()
	newE.ExitCode = code

	return &newE
}

// ExitCodeOf returns the first exit code set in the error chain, or 1.
func ExitCodeOf(err error) int {
	for err != nil {
		ae, ok := errors.AsType[*Error](err)
		if !ok {
			break
		}

		if ae.ExitCode > 0 {
			return ae.ExitCode
		}

		err = ae.Cause
	}

	return 1
}
