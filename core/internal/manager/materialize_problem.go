package manager

import (
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// MaterializeProblem maps an error of a JSON payload, of the MCP profiles or of the materialized files to the operator message that names it, with the parameters it renders with.
func MaterializeProblem(err error, agentName string) (clitext.Key, clitext.Params, bool) {
	if key, params, ok := clitext.PayloadProblem(err); ok {
		return key, params, true
	}
	if key, params, ok := profileProblem(err, agentName); ok {
		return key, params, true
	}
	return fileProblem(err)
}

func profileProblem(err error, agentName string) (clitext.Key, clitext.Params, bool) {
	if profileErr, ok := errors.AsType[*agent.UnknownProfileServerError](err); ok {
		return clitext.HostErrMCPProfileServer, clitext.Params{clitext.ParamAgent: agentName, clitext.ParamRole: profileErr.Role, clitext.ParamServer: profileErr.Server}, true
	}
	if roleErr, ok := errors.AsType[*agent.UnassignableRoleError](err); ok {
		accepted := clitext.Choices(agent.AssignableRoles())
		if roleErr.InProfile {
			return clitext.HostErrMCPProfileRole, clitext.Params{clitext.ParamAgent: agentName, clitext.ParamRole: roleErr.Role, clitext.ParamAccepted: accepted}, true
		}
		return clitext.HostErrMCPRole, clitext.Params{clitext.ParamRole: roleErr.Role, clitext.ParamAccepted: accepted}, true
	}
	if nullErr, ok := errors.AsType[*agent.NullProfileEntryError](err); ok {
		return clitext.HostErrMCPProfileNull, clitext.Params{clitext.ParamAgent: agentName, clitext.ParamRole: nullErr.Role}, true
	}
	if emptyErr, ok := errors.AsType[*agent.EmptyProfileServerError](err); ok {
		return clitext.HostErrMCPProfileEmpty, clitext.Params{clitext.ParamAgent: agentName, clitext.ParamRole: emptyErr.Role}, true
	}
	return "", nil, false
}

func fileProblem(err error) (clitext.Key, clitext.Params, bool) {
	if linkErr, ok := errors.AsType[*agent.SymlinkedFileError](err); ok {
		return clitext.HostErrMaterializeSymlink, clitext.Params{clitext.ParamPath: linkErr.Path}, true
	}
	if trackedErr, ok := errors.AsType[*agent.TrackedFileError](err); ok {
		return clitext.HostErrMCPTracked, clitext.Params{clitext.ParamPath: trackedErr.Path}, true
	}
	if secretErr, ok := errors.AsType[*agent.TrackedSecretError](err); ok {
		return clitext.HostErrMCPTrackedEnv, clitext.Params{clitext.ParamPath: secretErr.Path}, true
	}
	if gitErr, ok := errors.AsType[*agent.GitMissingError](err); ok {
		return clitext.HostErrMCPGitMissing, clitext.Params{clitext.ParamPath: gitErr.Path}, true
	}
	if handErr, ok := errors.AsType[*agent.HandEditedError](err); ok {
		return clitext.HostErrMCPHandEdited, clitext.Params{clitext.ParamPath: handErr.Path}, true
	}
	if foreignErr, ok := errors.AsType[*agent.ForeignFileError](err); ok {
		return clitext.HostErrMCPForeign, clitext.Params{clitext.ParamPath: foreignErr.Path}, true
	}
	if formatErr, ok := errors.AsType[*agent.SettingsFormatError](err); ok {
		return clitext.HostErrMCPSettingsFormat, clitext.Params{clitext.ParamPath: formatErr.Path}, true
	}
	if keyErr, ok := errors.AsType[*agent.SettingsKeyError](err); ok {
		return clitext.HostErrMCPSettingsKey, clitext.Params{clitext.ParamPath: keyErr.Path, clitext.ParamKey: keyErr.Key}, true
	}
	if inUseErr, ok := errors.AsType[*agent.FileInUseError](err); ok {
		return clitext.HostErrFileInUse, clitext.Params{clitext.ParamPath: inUseErr.Path}, true
	}
	if missingErr, ok := errors.AsType[*agent.MissingMCPEnvError](err); ok {
		return clitext.MCPErrEnvMissing, clitext.Params{clitext.ParamServer: missingErr.Server, clitext.ParamKey: missingErr.Key}, true
	}
	if serverErr, ok := errors.AsType[*contracts.UnsupportedServerError](err); ok {
		return clitext.HostErrMCPTransport, clitext.Params{clitext.ParamServer: serverErr.Server, clitext.ParamTransport: serverErr.Transport, clitext.ParamProvider: serverErr.Backend}, true
	}
	return "", nil, false
}

func (h *Handler) mcpDropNotice(lang i18n.Language, selection agent.MCPSelection) string {
	if !selection.Applied || len(selection.Dropped) == 0 {
		return ""
	}
	return h.textIn(lang, clitext.MCPDropped, clitext.Params{
		clitext.ParamRole:    selection.Role,
		clitext.ParamDropped: clitext.Enumeration(selection.Dropped),
	})
}

func mcpProfileNotice(selection agent.MCPSelection) (contracts.Notice, bool) {
	if !selection.Applied {
		return contracts.Notice{}, false
	}
	role := contracts.Text(roleParam, selection.Role)
	kept, dropped := strings.Join(selection.Kept, ", "), strings.Join(selection.Dropped, ", ")
	switch {
	case len(selection.Kept) == 0 && len(selection.Dropped) == 0:
		return contracts.Notice{Code: contracts.CodeSessionMCPProfileNone, Args: []contracts.Arg{role}}, true
	case len(selection.Kept) == 0:
		return contracts.Notice{Code: contracts.CodeSessionMCPProfileKeptNone, Args: []contracts.Arg{role, contracts.Text(droppedParam, dropped)}}, true
	case len(selection.Dropped) == 0:
		return contracts.Notice{Code: contracts.CodeSessionMCPProfileDroppedNone, Args: []contracts.Arg{role, contracts.Text(keptParam, kept)}}, true
	}
	return contracts.Notice{Code: contracts.CodeSessionMCPProfile, Args: []contracts.Arg{role, contracts.Text(keptParam, kept), contracts.Text(droppedParam, dropped)}}, true
}
