package provision

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrBusy is returned when another MCP change keeps the folders of the sessions until the operation deadline.
var ErrBusy = localized.NewSentinel(clitext.HostErrMCPBusy, "another MCP change is still running: wait for it to finish, then run the command again")

// UnknownAgentError reports a session whose agent is not registered.
type UnknownAgentError struct {
	Name string
}

func (e *UnknownAgentError) Error() string {
	return fmt.Sprintf("unknown agent %q: create it with `agent create %s`", e.Name, e.Name)
}

// Notice returns the notice that renders UnknownAgentError in the caller's language.
func (e *UnknownAgentError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnknownAgent, Args: []contracts.Arg{contracts.Text("Name", e.Name)}}
}

// RefreshError reports a session whose folder could not be written again after a change of the MCP sets.
type RefreshError struct {
	Session string
	Err     error
}

func (e *RefreshError) Error() string {
	return fmt.Sprintf("refresh the MCP servers of %q: %v", e.Session, e.Err)
}

func (e *RefreshError) Unwrap() error {
	return e.Err
}

// RollbackError reports a failed change whose previous MCP set could not be put back.
type RollbackError struct {
	Cause    error
	Rollback error
}

func (e *RollbackError) Error() string {
	return fmt.Sprintf("the previous MCP set could not be put back: %v; putting it back failed too: %v", e.Cause, e.Rollback)
}

func (e *RollbackError) Unwrap() []error {
	return []error{e.Cause, e.Rollback}
}

type refusalError struct {
	cause  error
	key    clitext.Key
	params clitext.Params
	named  bool
}

func (e *refusalError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *refusalError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.named {
		return messages.For(lang).Text(e.key, e.params)
	}
	return messages.CausedText(lang, e.cause, e.key, e.params)
}

func (e *refusalError) Unwrap() error {
	return e.cause
}

func agentRefusal(agentName string, cause error) error {
	if key, params, named := agent.MaterializeProblem(cause, agentName); named {
		return &refusalError{cause: cause, key: key, params: params, named: true}
	}
	return &refusalError{cause: cause, key: clitext.HostErrProvisionAgent, params: clitext.Params{clitext.ParamAgent: agentName}}
}

func sessionRefusal(session string, cause error) error {
	if key, params, named := agent.MaterializeProblem(cause, ""); named {
		return &refusalError{cause: cause, key: key, params: params, named: true}
	}
	return &refusalError{cause: cause, key: clitext.HostErrProvisionSession, params: clitext.Params{clitext.ParamSession: session}}
}
