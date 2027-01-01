package turn

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const maxIDLength = 128

// IDError reports a supplied turn_id that cannot be carried safely
// through argv and JSON-line protocol surfaces.
type IDError struct {
	Reason string
	key    clitext.Key
	params clitext.Params
}

func (e *IDError) Error() string {
	return "invalid turn-id: " + e.Reason
}

// MessageKey returns the catalog key of the refusal.
func (e *IDError) MessageKey() clitext.Key { return e.key }

// MessageParams returns the values the message of the refusal carries.
func (e *IDError) MessageParams() clitext.Params { return e.params }

// NewID returns an identifier no other turn has.
func NewID() string {
	return "turn_" + rand.Text()
}

// ParseID returns the identifier a caller supplies, unchanged, or refuses it.
func ParseID(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", &IDError{Reason: "must not be empty", key: clitext.HostErrTurnIDEmpty}
	}
	if strings.HasPrefix(value, "--") {
		return "", &IDError{Reason: "must not look like a command flag", key: clitext.HostErrTurnIDFlag}
	}
	if len(value) > maxIDLength {
		return "", &IDError{
			Reason: fmt.Sprintf("must be at most %d bytes", maxIDLength),
			key:    clitext.HostErrTurnIDLength,
			params: clitext.Params{clitext.ParamMax: maxIDLength},
		}
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '-' || char == '_' || char == '.' || char == '~' {
			continue
		}
		return "", &IDError{
			Reason: fmt.Sprintf("contains unsafe character %q", char),
			key:    clitext.HostErrTurnIDUnsafe,
			params: clitext.Params{clitext.ParamValue: fmt.Sprintf("%q", char)},
		}
	}
	return value, nil
}
