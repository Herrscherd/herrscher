package agent

import (
	"encoding/json"
	"errors"
	"fmt"
)

type jsonOffsetError struct {
	offset int64
}

func (e *jsonOffsetError) Error() string {
	return fmt.Sprintf("invalid JSON at byte %d", e.offset)
}

// RedactJSONError keeps the byte offset of a JSON syntax error and drops the input byte it quotes, since that byte can belong to a secret.
func RedactJSONError(err error) error {
	syntax, ok := errors.AsType[*json.SyntaxError](err)
	if !ok {
		return err
	}
	return &jsonOffsetError{offset: syntax.Offset}
}
