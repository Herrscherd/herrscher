package agent

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// RolesRefusedError refuses the worker roles of an agent, for the reason its worker-models file cannot be used.
type RolesRefusedError struct {
	Agent string
	Cause error
}

// RolesRefusal returns why no worker can take a role of this agent, nil when its roles can be read.
func (a *Agent) RolesRefusal() error {
	if a.WorkerModelsErr == nil {
		return nil
	}
	return &RolesRefusedError{Agent: a.Name, Cause: a.WorkerModelsErr}
}

func (e *RolesRefusedError) Error() string {
	return fmt.Sprintf("worker roles of agent %q refused: %v", e.Agent, e.Cause)
}

func (e *RolesRefusedError) Unwrap() error {
	return e.Cause
}

// Phrase returns the refusal in lang. It shows neither the path of the file nor the text of the system.
func (e *RolesRefusedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	var refused *WorkerModelsError
	if errors.As(e.Cause, &refused) {
		if refused.Err != nil {
			return messages.For(lang).Text(unreadableRolesKey(refused.Err), clitext.Params{clitext.ParamName: e.Agent})
		}
		if key, known := refusedLineKey(refused.Reason); known {
			return messages.For(lang).Text(key, clitext.Params{clitext.ParamName: e.Agent, clitext.ParamLine: refused.Line})
		}
	}
	return messages.For(lang).Text(clitext.WorkerModelsUnreadableOther, clitext.Params{clitext.ParamName: e.Agent})
}

func unreadableRolesKey(err error) clitext.Key {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return clitext.WorkerModelsUnreadablePermission
	case errors.Is(err, ErrWorkerModelsIsDirectory):
		return clitext.WorkerModelsUnreadableDirectory
	case errors.Is(err, ErrWorkerModelsDanglingLink):
		return clitext.WorkerModelsUnreadableDanglingLink
	}
	return clitext.WorkerModelsUnreadableOther
}

func refusedLineKey(reason WorkerModelsReason) (clitext.Key, bool) {
	switch reason {
	case WorkerModelsMissingSeparator:
		return clitext.WorkerModelsMissingSeparator, true
	case WorkerModelsInvalidRole:
		return clitext.WorkerModelsInvalidRole, true
	case WorkerModelsInvalidModel:
		return clitext.WorkerModelsInvalidModel, true
	case WorkerModelsDuplicateRole:
		return clitext.WorkerModelsDuplicateRole, true
	}
	return "", false
}
