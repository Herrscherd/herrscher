package agent

import (
	"encoding/json"
	"errors"
	"fmt"
)

// PayloadDecodeCategory names the kind of JSON decode failure a PayloadDecodeError records.
type PayloadDecodeCategory string

// The categories of a JSON decode failure: a syntax error, a value of the wrong type, or any other decode error.
const (
	PayloadSyntax PayloadDecodeCategory = "syntax"
	PayloadType   PayloadDecodeCategory = "type"
	PayloadOther  PayloadDecodeCategory = "other"
)

// PayloadDecodeError is a JSON decode failure reduced to its category and byte offset. It never carries the input the decoder quoted, since that input can belong to a secret.
type PayloadDecodeError struct {
	Category PayloadDecodeCategory
	Offset   int64
}

func (e *PayloadDecodeError) Error() string {
	if e.Category == PayloadOther {
		return "invalid JSON payload"
	}
	return fmt.Sprintf("invalid JSON payload (%s) at byte %d", e.Category, e.Offset)
}

// RedactJSONError reduces a JSON decode error to a PayloadDecodeError that keeps only its category and offset. A nil error stays nil.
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
	return &PayloadDecodeError{Category: PayloadOther}
}
