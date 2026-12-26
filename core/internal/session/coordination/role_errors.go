package coordination

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

type unknownWorkerRoleError struct {
	Agent string
	Role  string
}

func (e *unknownWorkerRoleError) Error() string {
	return fmt.Sprintf("role %q is not configured for agent %q", e.Role, e.Agent)
}

func (e *unknownWorkerRoleError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.DelegateUnknownRole, clitext.Params{clitext.ParamAgent: e.Agent, clitext.ParamRole: e.Role})
}

type emptySlashRoleError struct {
	Agent string
}

func (e *emptySlashRoleError) Error() string {
	return fmt.Sprintf("agent %q is named with a slash but no role follows it: name the role after the slash, or remove the slash", e.Agent)
}

func (e *emptySlashRoleError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.DelegateEmptySlashRole, clitext.Params{clitext.ParamAgent: e.Agent})
}

type noAgentNameError struct{}

func (e *noAgentNameError) Error() string {
	return "no agent is named before the slash: name the agent, then its role after the slash"
}

func (e *noAgentNameError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.DelegateNoAgentName, nil)
}

type noVendorRoleError struct {
	Agent string
	Role  string
	Model string
}

func (e *noVendorRoleError) Error() string {
	return fmt.Sprintf("as %s/%s (model %s): no backend resolves, so the model cannot be checked", e.Agent, e.Role, e.Model)
}

func (e *noVendorRoleError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.DelegateNoVendor, clitext.Params{clitext.ParamAgent: e.Agent, clitext.ParamRole: e.Role, clitext.ParamModel: e.Model})
}

type roleModelMismatchError struct {
	Agent     string
	Role      string
	Requested string
	Mapped    string
}

func (e *roleModelMismatchError) Error() string {
	return fmt.Sprintf("model %q is not the one mapped to role %q of agent %q, which is %q", e.Requested, e.Role, e.Agent, e.Mapped)
}

func (e *roleModelMismatchError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.DelegateModelMismatch, clitext.Params{clitext.ParamAgent: e.Agent, clitext.ParamRole: e.Role, clitext.ParamRequested: e.Requested, clitext.ParamMapped: e.Mapped})
}

type noRoleAgentError struct {
	Role string
}

func (e *noRoleAgentError) Error() string {
	return fmt.Sprintf("no agent declares role %q and matches the task", e.Role)
}

func (e *noRoleAgentError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.RouteNoRoleAgent, clitext.Params{clitext.ParamRole: e.Role})
}

type roleConflictError struct {
	Agent string
	Role  string
	Slash string
}

func (e *roleConflictError) Error() string {
	return fmt.Sprintf("agent %q is named with role %q and with role %q, name only one role", e.Agent, e.Slash, e.Role)
}

func (e *roleConflictError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.DelegateRoleConflict, clitext.Params{clitext.ParamAgent: e.Agent, clitext.ParamRole: e.Role, clitext.ParamSlash: e.Slash})
}

type modelWithoutRoleError struct {
	Agent string
	Model string
}

func (e *modelWithoutRoleError) Error() string {
	return fmt.Sprintf("model %q needs a worker role of agent %q, name one as %s/<role>", e.Model, e.Agent, e.Agent)
}

func (e *modelWithoutRoleError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.DelegateModelWithoutRole, clitext.Params{clitext.ParamAgent: e.Agent, clitext.ParamModel: e.Model})
}
