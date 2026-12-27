package provision

import (
	"errors"
	"fmt"
	"slices"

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

// Phrase says in lang which session kept its former servers, followed by the reason.
func (e *RefreshError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, agent.Explain(e.Err, ""), clitext.MCPErrRefresh, clitext.Params{clitext.ParamSession: e.Session})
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

// Phrase says in lang that the previous set is lost, followed by each failure that led there.
func (e *RollbackError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	causes := clitext.JoinedBranches(e.Cause)
	if len(causes) == 0 {
		causes = []error{e.Cause}
	}
	again := &refusalError{cause: e.Rollback, key: clitext.MCPErrRollbackAlso}
	return messages.CausedText(lang, errors.Join(append(slices.Clone(causes), again)...), clitext.MCPErrRollback, nil)
}

type refusalError struct {
	cause  error
	key    clitext.Key
	params clitext.Params
}

func (e *refusalError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *refusalError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.cause, e.key, e.params)
}

func (e *refusalError) Unwrap() error {
	return e.cause
}

func agentRefusal(agentName string, cause error) error {
	return refusal(agent.Explain(cause, agentName), clitext.HostErrProvisionAgent, clitext.Params{clitext.ParamAgent: agentName})
}

func sessionRefusal(session string, cause error) error {
	return refusal(agent.Explain(cause, ""), clitext.HostErrProvisionSession, clitext.Params{clitext.ParamSession: session})
}

func refusal(explained error, key clitext.Key, params clitext.Params) error {
	if _, named := errors.AsType[*agent.ProblemError](explained); named {
		return explained
	}
	return &refusalError{cause: explained, key: key, params: params}
}
