package mcpregistry

import "strconv"

// Refusal says why a [Registry] will not do what it was asked.
type Refusal string

// Refusals of a [Registry].
const (
	RefusedNoName           Refusal = "no server is named"
	RefusedName             Refusal = "not a valid server name"
	RefusedUnknown          Refusal = "no such server"
	RefusedExists           Refusal = "the server is already registered"
	RefusedDisabled         Refusal = "the server is disabled"
	RefusedTransport        Refusal = "not a transport of a server"
	RefusedTarget           Refusal = "a server has either a command or a URL"
	RefusedEnvKey           Refusal = "not a valid environment variable"
	RefusedEnvNewline       Refusal = "the environment value holds a newline"
	RefusedEnvNUL           Refusal = "the environment value holds a NUL"
	RefusedEnvShort         Refusal = "the environment value is too short to be masked"
	RefusedNoTool           Refusal = "no tool is named"
	RefusedTool             Refusal = "not a valid tool name"
	RefusedToolRule         Refusal = "not a tool rule"
	RefusedLoading          Refusal = "not a loading of an MCP server"
	RefusedTargets          Refusal = "more than one of an agent, a session and the default is named"
	RefusedReserved         Refusal = "the name is reserved for the self tools of the sessions"
	RefusedSelfToolsScope   Refusal = "the self tools are switched for one session only"
	RefusedSelfToolsOff     Refusal = "the self tools are off for every session"
	RefusedImportRead       Refusal = "the file cannot be read"
	RefusedImportLink       Refusal = "the file is a symbolic link"
	RefusedImportNotFile    Refusal = "not a regular file"
	RefusedImportTooLarge   Refusal = "the file is too large"
	RefusedImportTracked    Refusal = "the file is tracked by git and was not trusted"
	RefusedImportParse      Refusal = "the file declares no valid servers"
	RefusedVault            Refusal = "the vault does not give or take the values of the server"
	RefusedForget           Refusal = "the values of the server cannot be erased from the vault"
	RefusedNotRemote        Refusal = "the server has no URL to sign in to"
	RefusedOtherOwner       Refusal = "the server is signed in for someone else"
	RefusedConnect          Refusal = "the sign in did not go through"
	RefusedSignInExpired    Refusal = "the sign in of the server must be done again"
	RefusedProvider         Refusal = "the provider of the server did not answer"
	RefusedCaller           Refusal = "the caller does not hold the token of the session"
	RefusedHeaders          Refusal = "the server is not signed in for the session"
	RefusedHeadersProvider  Refusal = "the provider of the server did not answer the session"
	RefusedHeadersTransport Refusal = "the server would receive the token of the session in clear"
)

// RefusedError is a [Refusal] and what it is about: a server, a tool, a rule, a transport, a file, a session or an
// environment variable, whose server is then named by Server. Cause is the failure behind the refusal, when there is one.
type RefusedError struct {
	Refusal Refusal
	Subject string
	Server  string
	Cause   error
}

func (e *RefusedError) Error() string {
	text := strconv.Quote(e.Subject) + ": " + string(e.Refusal)
	if e.Cause != nil {
		text += ": " + e.Cause.Error()
	}
	return text
}

func (e *RefusedError) Unwrap() error {
	return e.Cause
}

func refuse(refusal Refusal, subject string) error {
	return &RefusedError{Refusal: refusal, Subject: subject}
}

func refuseFor(cause error, refusal Refusal, subject string) error {
	return &RefusedError{Refusal: refusal, Subject: subject, Cause: cause}
}

func refuseVariable(refusal Refusal, server, key string) error {
	return &RefusedError{Refusal: refusal, Subject: key, Server: server}
}
