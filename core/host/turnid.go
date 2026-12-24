package host

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const maxTurnIDLength = 128

// TurnIDError reports a supplied seed turn_id that cannot be carried safely
// through argv and JSON-line protocol surfaces.
type TurnIDError struct {
	Reason string
	key    clitext.Key
	params clitext.Params
}

func (e *TurnIDError) Error() string {
	return "invalid turn-id: " + e.Reason
}

// MessageKey returns the catalog key of the refusal.
func (e *TurnIDError) MessageKey() clitext.Key { return e.key }

// MessageParams returns the values the message of the refusal carries.
func (e *TurnIDError) MessageParams() clitext.Params { return e.params }

func newTurnID() string {
	return "turn_" + rand.Text()
}

func resolveTurnID(value string, supplied bool) (string, error) {
	if !supplied {
		return newTurnID(), nil
	}
	if strings.TrimSpace(value) == "" {
		return "", &TurnIDError{Reason: "must not be empty", key: clitext.HostErrTurnIDEmpty}
	}
	if strings.HasPrefix(value, "--") {
		return "", &TurnIDError{Reason: "must not look like a command flag", key: clitext.HostErrTurnIDFlag}
	}
	if len(value) > maxTurnIDLength {
		return "", &TurnIDError{
			Reason: fmt.Sprintf("must be at most %d bytes", maxTurnIDLength),
			key:    clitext.HostErrTurnIDLength,
			params: clitext.Params{clitext.ParamMax: maxTurnIDLength},
		}
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '-' || char == '_' || char == '.' || char == '~' {
			continue
		}
		return "", &TurnIDError{
			Reason: fmt.Sprintf("contains unsafe character %q", char),
			key:    clitext.HostErrTurnIDUnsafe,
			params: clitext.Params{clitext.ParamValue: fmt.Sprintf("%q", char)},
		}
	}
	return value, nil
}
