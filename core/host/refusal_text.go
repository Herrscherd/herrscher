package host

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func authzRefusalText(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	denied, found := errors.AsType[*accessDeniedError](err)
	if !found || denied.Reason != "" {
		return "", false
	}
	key, params, known := refusalMessage(denied.Refusal)
	if !known {
		return "", false
	}
	return renderText(cliMessages, lang, key, params), true
}

func refusalMessage(refusal authz.Refusal) (clitext.Key, clitext.Params, bool) {
	switch refusal.Kind {
	case authz.RefusalOtherSession:
		return clitext.HostFaultRefusalOtherSession, clitext.Params{
			clitext.ParamVerb:       refusal.Verb,
			clitext.ParamSession:    refusal.Session,
			clitext.ParamOwnSession: refusal.OwnSession,
		}, true
	case authz.RefusalOtherPerson:
		return clitext.HostFaultRefusalOtherPerson, clitext.Params{
			clitext.ParamVerb:      refusal.Verb,
			clitext.ParamSession:   refusal.Session,
			clitext.ParamOwner:     refusal.Owner,
			clitext.ParamPrincipal: refusal.Principal,
			clitext.ParamPerson:    refusal.Person,
		}, true
	case authz.RefusalNeedsRole:
		return clitext.HostFaultRefusalNeedsRole, clitext.Params{
			clitext.ParamVerb:      refusal.Verb,
			clitext.ParamNeeded:    refusal.Needed.String(),
			clitext.ParamPrincipal: refusal.Principal,
			clitext.ParamHeld:      refusal.Held.String(),
		}, true
	case authz.RefusalNoRole:
		return clitext.HostFaultRefusalNoRole, clitext.Params{clitext.ParamVerb: refusal.Verb}, true
	case authz.RefusalNoLevel:
		return clitext.HostFaultRefusalNoLevel, clitext.Params{
			clitext.ParamVerb:      refusal.Verb,
			clitext.ParamLevel:     refusal.Level.String(),
			clitext.ParamPrincipal: refusal.Principal,
			clitext.ParamHeld:      refusal.Held.String(),
		}, true
	case authz.RefusalNeverForSession:
		return clitext.HostFaultRefusalNeverForSession, clitext.Params{clitext.ParamVerb: refusal.Verb}, true
	case authz.RefusalSessionCreate:
		key, err := clitext.DeclaredKey(refusal.Key)
		return key, clitext.Params{clitext.ParamVerb: refusal.Verb}, err == nil
	case authz.RefusalSessionAlone:
		return clitext.HostFaultRefusalSessionAlone, clitext.Params{clitext.ParamVerb: refusal.Verb}, true
	case authz.RefusalSessionUnnamed:
		return clitext.HostFaultRefusalSessionUnnamed, clitext.Params{clitext.ParamVerb: refusal.Verb}, true
	case authz.RefusalNoPrincipal:
		return clitext.HostFaultRefusalNoPrincipal, clitext.Params{clitext.ParamVerb: refusal.Verb}, true
	case authz.RefusalAttachOther:
		return clitext.HostFaultRefusalAttachOther, clitext.Params{
			clitext.ParamVerb:       refusal.Verb,
			clitext.ParamSession:    refusal.Session,
			clitext.ParamOwnSession: refusal.OwnSession,
		}, true
	case authz.RefusalNone:
	}
	return "", nil, false
}
