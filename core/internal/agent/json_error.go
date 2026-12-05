package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// PayloadDecodeCategory names the kind of JSON decode failure a PayloadDecodeError records.
type PayloadDecodeCategory string

// The categories of a JSON decode failure: a syntax error, a value of the wrong type, a failed read of the input, or any other decode error.
const (
	PayloadSyntax PayloadDecodeCategory = "syntax"
	PayloadType   PayloadDecodeCategory = "type"
	PayloadRead   PayloadDecodeCategory = "read"
	PayloadOther  PayloadDecodeCategory = "other"
)

// PayloadDecodeError is a JSON decode failure reduced to its category and byte offset, without the input the decoder quoted, which can belong to a secret.
type PayloadDecodeError struct {
	Category PayloadDecodeCategory
	Offset   int64
}

func (e *PayloadDecodeError) Error() string {
	switch e.Category {
	case PayloadSyntax, PayloadType:
		return fmt.Sprintf("invalid JSON payload (%s) at byte %d", e.Category, e.Offset)
	case PayloadRead:
		return "invalid JSON payload (read)"
	case PayloadOther:
		return "invalid JSON payload"
	}
	return "invalid JSON payload"
}

// RedactJSONError reduces a JSON decode error to a PayloadDecodeError that keeps only its category and offset.
func RedactJSONError(err error) error {
	if err == nil {
		return nil
	}
	if payload, ok := errors.AsType[*PayloadDecodeError](err); ok {
		return payload
	}
	if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
		return &PayloadDecodeError{Category: PayloadSyntax, Offset: syntax.Offset}
	}
	if typed, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		return &PayloadDecodeError{Category: PayloadType, Offset: typed.Offset}
	}
	if isReadFailure(err) {
		return &PayloadDecodeError{Category: PayloadRead}
	}
	return &PayloadDecodeError{Category: PayloadOther}
}

func isReadFailure(err error) bool {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return false
	}
	_, invalid := errors.AsType[*json.InvalidUnmarshalError](err)
	return !invalid
}
