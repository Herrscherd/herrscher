// Package daemonclient finds the daemon that serves a state file and hands it commands.
package daemonclient

import (
	"context"
	"errors"
	"io/fs"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// ServedInstance reports the instance id the daemon serving statePath froze
// into its state file, so a client finds the sockets it listens on. optID is
// only the fallback for a state file that holds no id yet, in which case no
// daemon has booted on it and nothing is listening either. A state that cannot
// be read, a format refusal included, is an error and names no daemon. An empty
// statePath names no state file, so optID is the answer.
func ServedInstance(statePath, optID string) (string, error) {
	if statePath == "" {
		return optID, nil
	}
	hostState, err := state.ReadState(statePath)
	if err != nil {
		return "", err
	}
	if hostState.InstanceID == "" {
		return optID, nil
	}
	return hostState.InstanceID, nil
}

// StoredInstance reports the instance id frozen into the state at statePath,
// empty for a state that holds none, and an error when the state cannot be read.
func StoredInstance(statePath string) (string, error) {
	hostState, err := state.ReadState(statePath)
	if err != nil {
		return "", &stateUnreadableError{path: statePath, cause: err}
	}
	return hostState.InstanceID, nil
}

type stateUnreadableError struct {
	path  string
	cause error
}

func (e *stateUnreadableError) Error() string {
	return "state " + e.path + " unreadable: " + e.cause.Error()
}

func (e *stateUnreadableError) Unwrap() error { return e.cause }

// UnreadableText renders in lang why StoredInstanceID could not read the state.
func UnreadableText(messages *clitext.Messages, lang i18n.Language, err error) string {
	unreadable, ok := errors.AsType[*stateUnreadableError](err)
	if !ok {
		return err.Error()
	}
	detail := unreadable.cause
	if pathErr, isPath := errors.AsType[*fs.PathError](detail); isPath {
		detail = pathErr.Err
	}
	return messages.Line(lang, clitext.HealthStateUnreadable, clitext.Params{clitext.ParamPath: unreadable.path}) + messages.CauseDetail(i18n.Resolve(lang), detail)
}

// Forward hands a raw argv to the daemon serving statePath and returns what it answered, without interpreting
// either end. It reports false when no daemon listens, and a state that cannot be read as handled with its error, so the
// refusal reaches the operator instead of reading as an unknown verb.
func Forward(ctx context.Context, layout runtimedir.Layout, statePath, optID string, argv []string) (string, bool, error) {
	instanceID, err := ServedInstance(statePath, optID)
	if err != nil {
		return "", true, err
	}
	return daemonlink.Forward(ctx, layout, daemonlink.CommandTarget(layout, instanceID), argv)
}
