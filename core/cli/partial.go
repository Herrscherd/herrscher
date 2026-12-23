package cli

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// PartialError is a failure that still produced output. PartialOutput is the text
// the command produced before it failed, empty when it produced none.
type PartialError interface {
	error
	PartialOutput() string
}

// PartialOutputOf returns the output that err carries from a failed command, or the
// empty string when err carries none, even when it is wrapped.
func PartialOutputOf(err error) string {
	partial, ok := errors.AsType[PartialError](err)
	if !ok {
		return ""
	}
	return partial.PartialOutput()
}

type stoppedError struct {
	cause  error
	result contracts.Result
}

// Stopped wraps cause as a failure that still carries the result the command produced before it stopped.
func Stopped(cause error, result contracts.Result) error {
	return stoppedError{cause: cause, result: result}
}

func (e stoppedError) Error() string { return e.cause.Error() }

func (e stoppedError) Unwrap() error { return e.cause }

type partialError struct {
	err     error
	partial string
}

func (e partialError) Error() string { return e.err.Error() }

func (e partialError) Unwrap() error { return e.err }

func (e partialError) PartialOutput() string { return e.partial }
