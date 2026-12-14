package clitext

import (
	"strconv"

	"github.com/Herrscherd/herrscher/core/language"
)

// CloneUnsupportedFailure reports a clone asked of a host that cannot clone.
func CloneUnsupportedFailure(host string) *MessageError {
	return newParamError(HostErrCloneUnsupported, Params{ParamHost: host})
}

// AccountVendorFailure reports an account whose vendor cannot be resolved for the session.
func AccountVendorFailure(account string) *MessageError {
	return newParamError(HostErrAccountVendor, Params{ParamAccount: account})
}

// AccountRemoteFailure reports an account requested while the backend runs remotely.
func AccountRemoteFailure(account string) *MessageError {
	return newParamError(HostErrAccountRemote, Params{ParamAccount: account})
}

// AccountHostFailure reports an account requested for a session placed on another host.
func AccountHostFailure(account, host string) *MessageError {
	return newParamError(HostErrAccountHost, Params{ParamAccount: account, ParamHost: host})
}

// AgentHasBotFailure reports an agent that still holds a bot token on a gateway.
func AgentHasBotFailure(name string) *MessageError {
	return newParamError(HostErrAgentHasBot, Params{ParamName: name})
}

// WorkspaceTakenFailure reports a new session whose folder is the recorded folder of another session.
func WorkspaceTakenFailure(name, owner, path string) *MessageError {
	return newParamError(HostErrWorkspaceTaken, Params{
		ParamName:  strconv.Quote(name),
		ParamOwner: strconv.Quote(owner),
		ParamPath:  strconv.Quote(path),
	})
}

// WorkspaceSharedFailure reports a session to close whose folder is the recorded folder of another session.
func WorkspaceSharedFailure(name, owner, path, from, file string) *MessageError {
	return newParamError(HostErrWorkspaceShared, Params{
		ParamName:  strconv.Quote(name),
		ParamOwner: strconv.Quote(owner),
		ParamPath:  strconv.Quote(path),
		ParamFrom:  strconv.Quote(from),
		ParamFile:  file,
	})
}

// UnsupportedLangFailure reports a language tag that names no supported language where auto is accepted.
func UnsupportedLangFailure(tag string) *MessageError {
	return newParamErrorFor(HostErrUnsupportedLang, Params{ParamLang: tag, ParamChoices: choiceList(language.Choices)}, language.ErrUnsupportedLang)
}

// UnsupportedLangWithoutAutoFailure reports a language tag that names no supported language where auto is refused.
func UnsupportedLangWithoutAutoFailure(tag string) *MessageError {
	return newParamErrorFor(HostErrUnsupportedLang, Params{ParamLang: tag, ParamChoices: choiceList(language.ChoicesWithoutAuto)}, language.ErrUnsupportedLang)
}

// SessionLimitFailure reports a session creation that would exceed the maximum number of sessions.
func SessionLimitFailure(limit int) *MessageError {
	return newParamError(HostErrSessionLimit, Params{ParamCount: limit})
}

// SessionCloseUnsavedFailure reports a session stopped to be closed whose removal could not be saved.
func SessionCloseUnsavedFailure(name, reason string) *MessageError {
	return newParamError(SessionCloseUnsaved, Params{ParamName: name, ParamErr: reason})
}

// SessionWorkdirGoneFailure reports a resume of a session whose folder no longer exists.
func SessionWorkdirGoneFailure(name string) *MessageError {
	return newParamError(SessionWorkdirGone, Params{ParamName: name})
}
