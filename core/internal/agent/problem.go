package agent

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// ProblemError is a failure of the MCP profiles or of the materialized files, told by the operator message that names it.
type ProblemError struct {
	cause  error
	key    clitext.Key
	params clitext.Params
}

func (e *ProblemError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *ProblemError) Unwrap() error {
	return e.cause
}

// Phrase says the problem in lang.
func (e *ProblemError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(e.key, e.params)
}

// Explain gives err the operator message that names it, for the agent agentName, and leaves an error no message names unchanged. The failures joined in err are explained one by one.
func Explain(err error, agentName string) error {
	branches := clitext.JoinedBranches(err)
	if len(branches) == 0 {
		return explainOne(err, agentName)
	}
	explained := make([]error, 0, len(branches))
	for _, branch := range branches {
		explained = append(explained, explainOne(branch, agentName))
	}
	return errors.Join(explained...)
}

func explainOne(err error, agentName string) error {
	key, params, named := MaterializeProblem(err, agentName)
	if !named {
		return err
	}
	return &ProblemError{cause: err, key: key, params: params}
}
