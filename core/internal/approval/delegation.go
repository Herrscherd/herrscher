package approval

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrEscalation refuses a worker whose mode lets through what the mode of its leader does not.
var ErrEscalation = localized.NewSentinel(clitext.HostFaultDelegatePostureEscalation, "a worker cannot run under a more permissive approval mode than the session that delegates to it")

// UnknownModeError reports the name of a mode that is not one of Modes().
type UnknownModeError struct {
	Mode string
}

func (e *UnknownModeError) Error() string {
	return fmt.Sprintf("unknown approval mode %q: %s", e.Mode, clitext.Choices(ModeNames()).Text(i18n.English))
}

// Notice returns the notice that renders UnknownModeError in the caller's language.
func (e *UnknownModeError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnknownApprovalMode, Args: []contracts.Arg{contracts.Text("Mode", e.Mode), contracts.List("Modes", ModeNames())}}
}

// CheckMode refuses the name of a mode that is not one of Modes().
func CheckMode(name string) error {
	if _, known := ParseMode(name); !known {
		return &UnknownModeError{Mode: name}
	}
	return nil
}

// Delegation says which mode a leader may give to its workers.
type Delegation struct {
	leader   Mode
	standing Mode
}

// NewDelegation reads the mode of the leader and the one the daemon gives to a session that names none. A leader without a
// mode runs under the standing one, and a daemon without one asks.
func NewDelegation(leader, standing string) Delegation {
	daemon := parseModeOr(standing, ModeAsk)
	return Delegation{leader: parseModeOr(leader, daemon), standing: daemon}
}

// Grant returns the mode a worker runs under when it asks for requested. It returns none when the worker asks for none and the
// standing mode suits it, and the one of the leader when the standing mode would let more through.
func (d Delegation) Grant(requested string) (string, error) {
	if requested == "" {
		if Covers(d.leader, d.standing) {
			return "", nil
		}
		return d.leader.String(), nil
	}
	mode, known := ParseMode(requested)
	if !known {
		return "", &UnknownModeError{Mode: requested}
	}
	if !Covers(d.leader, mode) {
		return "", ErrEscalation
	}
	return mode.String(), nil
}

// Allow refuses a mode granted earlier that the leader no longer covers.
func (d Delegation) Allow(granted string) error {
	if !Covers(d.leader, parseModeOr(granted, d.standing)) {
		return ErrEscalation
	}
	return nil
}

func parseModeOr(name string, fallback Mode) Mode {
	if mode, known := ParseMode(name); known {
		return mode
	}
	return fallback
}
