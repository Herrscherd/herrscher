package accesscmd

import (
	"errors"
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access"
)

func explain(messages *clitext.Messages, lang i18n.Language, err error) error {
	refused, ok := errors.AsType[*access.RefusedError](err)
	if !ok {
		return err
	}
	key, params := phrase(refused)
	if key == "" {
		return err
	}
	return messages.Failure(lang, err, key, clitext.Printable(params))
}

func phrase(refused *access.RefusedError) (clitext.Key, clitext.Params) {
	choices := clitext.Choices(refused.Choices)
	switch refused.Refusal {
	case access.RefusedNoPrincipal:
		return clitext.HostFaultPrincipalExample, nil
	case access.RefusedLocal:
		return clitext.HostFaultLocalPrincipalRole, nil
	case access.RefusedSessionRole:
		return clitext.AuthzRoleGrantSession, clitext.Params{clitext.ParamPrincipal: fmt.Sprintf("%#q", refused.Subject)}
	case access.RefusedNoRole:
		return clitext.AuthzRoleGrantRequired, clitext.Params{clitext.ParamChoices: choices}
	case access.RefusedUnknownRole:
		return clitext.AuthzRoleGrantUnknown, clitext.Params{clitext.ParamName: refused.Subject, clitext.ParamChoices: choices}
	case access.RefusedNotHeld:
		return clitext.AuthzRoleNotHeld, clitext.Params{clitext.ParamPrincipal: refused.Subject}
	case access.RefusedNoGroup:
		return clitext.HostRoleMapGroupMissing, nil
	case access.RefusedOwnerMapping:
		return clitext.HostRoleMapOwnerRefused, nil
	case access.RefusedMappedRole:
		return clitext.HostRoleMapUnknownRole, clitext.Params{clitext.ParamRole: refused.Subject, clitext.ParamRoles: choices}
	case access.RefusedNotMapped:
		return clitext.HostRoleMapAbsent, clitext.Params{clitext.ParamGroup: refused.Subject}
	}
	return "", nil
}
