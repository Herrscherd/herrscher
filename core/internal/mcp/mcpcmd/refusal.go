package mcpcmd

import (
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
)

type trackedImportError struct {
	from  string
	cause error
}

func (e *trackedImportError) Error() string {
	return fmt.Sprintf("mcp import: %s is tracked by git, read it and run the import again with --trust-tracked", e.from)
}

func (e *trackedImportError) Unwrap() error {
	return e.cause
}

func (e *trackedImportError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeMCPImportTracked, Args: []contracts.Arg{contracts.Text("From", e.from)}}
}

// Explain returns err in the words of lang where it holds a [*mcpregistry.RefusedError], which it still wraps, and err itself
// otherwise. Each part of a joined error is explained on its own.
func Explain(messages *clitext.Messages, lang i18n.Language, err error) error {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		parts := make([]error, 0, len(joined.Unwrap()))
		for _, part := range joined.Unwrap() {
			parts = append(parts, Explain(messages, lang, part))
		}
		return errors.Join(parts...)
	}
	refused, ok := errors.AsType[*mcpregistry.RefusedError](err)
	if !ok {
		return err
	}
	answer, ok := answers()[refused.Refusal]
	if !ok {
		return err
	}
	return answer(speaker{messages: messages, lang: lang}, refused)
}

type speaker struct {
	messages *clitext.Messages
	lang     i18n.Language
}

func (voice speaker) failure(refused *mcpregistry.RefusedError, key clitext.Key, params clitext.Params) error {
	return voice.messages.Failure(voice.lang, refused, key, clitext.Printable(params))
}

type answer func(speaker, *mcpregistry.RefusedError) error

func answers() map[mcpregistry.Refusal]answer {
	return map[mcpregistry.Refusal]answer{
		mcpregistry.RefusedNoName:           saying(clitext.MCPErrNoName),
		mcpregistry.RefusedName:             naming(clitext.MCPErrName, clitext.ParamName),
		mcpregistry.RefusedUnknown:          naming(clitext.MCPErrUnknown, clitext.ParamName),
		mcpregistry.RefusedExists:           naming(clitext.MCPErrExists, clitext.ParamName),
		mcpregistry.RefusedDisabled:         naming(clitext.MCPErrDisabled, clitext.ParamName),
		mcpregistry.RefusedTransport:        choosing(clitext.MCPErrTransport, clitext.ParamTransport, clitext.Choices(mcp.Transports())),
		mcpregistry.RefusedTarget:           saying(clitext.MCPErrTarget),
		mcpregistry.RefusedEnvKey:           blamingDeclaration,
		mcpregistry.RefusedEnvNewline:       namingVariable(clitext.MCPErrEnvValueNewline),
		mcpregistry.RefusedEnvNUL:           namingVariable(clitext.MCPErrEnvValueNUL),
		mcpregistry.RefusedEnvShort:         namingVariable(clitext.MCPErrEnvShort),
		mcpregistry.RefusedNoTool:           saying(clitext.MCPErrNoTool),
		mcpregistry.RefusedTool:             naming(clitext.MCPErrTool, clitext.ParamTool),
		mcpregistry.RefusedToolRule:         choosing(clitext.MCPErrToolRule, clitext.ParamRule, clitext.Choices(ToolRuleNames())),
		mcpregistry.RefusedLoading:          choosing(clitext.MCPErrLoading, clitext.ParamMode, clitext.Choices(LoadingNames())),
		mcpregistry.RefusedTargets:          saying(clitext.MCPErrScope),
		mcpregistry.RefusedReserved:         naming(clitext.MCPErrReserved, clitext.ParamName),
		mcpregistry.RefusedSelfToolsScope:   saying(clitext.MCPErrSelfToolsScope),
		mcpregistry.RefusedSelfToolsOff:     saying(clitext.MCPErrSelfToolsOff),
		mcpregistry.RefusedImportRead:       naming(clitext.MCPErrImportRead, clitext.ParamFrom),
		mcpregistry.RefusedImportLink:       naming(clitext.MCPErrImportLink, clitext.ParamFrom),
		mcpregistry.RefusedImportNotFile:    naming(clitext.MCPErrImportNotFile, clitext.ParamFrom),
		mcpregistry.RefusedImportTooLarge:   naming(clitext.MCPErrImportTooLarge, clitext.ParamFrom),
		mcpregistry.RefusedImportTracked:    askingForTrust,
		mcpregistry.RefusedImportParse:      blamingDocument,
		mcpregistry.RefusedVault:            blamingDeclaration,
		mcpregistry.RefusedForget:           naming(clitext.MCPErrForget, clitext.ParamName),
		mcpregistry.RefusedNotRemote:        naming(clitext.MCPErrConnectNotRemote, clitext.ParamName),
		mcpregistry.RefusedOtherOwner:       naming(clitext.MCPErrConnectOtherOwner, clitext.ParamName),
		mcpregistry.RefusedConnect:          blamingSignIn,
		mcpregistry.RefusedSignInExpired:    naming(clitext.MCPErrOAuthExpired, clitext.ParamName),
		mcpregistry.RefusedProvider:         naming(clitext.MCPErrOAuthUnavailable, clitext.ParamName),
		mcpregistry.RefusedCaller:           notifying(clitext.McpHeaderUnauthenticated, contracts.CodeMCPHeaderUnauthenticated),
		mcpregistry.RefusedHeaders:          notifying(clitext.McpHeaderNotYours, contracts.CodeMCPHeaderNotYours),
		mcpregistry.RefusedHeadersProvider:  notifying(clitext.McpHeaderUnavailable, contracts.CodeMCPHeaderUnavailable),
		mcpregistry.RefusedHeadersTransport: notifying(clitext.McpHeaderInsecure, contracts.CodeMCPHeaderInsecure),
	}
}

func saying(key clitext.Key) answer {
	return func(voice speaker, refused *mcpregistry.RefusedError) error {
		return voice.failure(refused, key, nil)
	}
}

func naming(key clitext.Key, param string) answer {
	return func(voice speaker, refused *mcpregistry.RefusedError) error {
		return voice.failure(refused, key, clitext.Params{param: refused.Subject})
	}
}

func namingVariable(key clitext.Key) answer {
	return func(voice speaker, refused *mcpregistry.RefusedError) error {
		return voice.failure(refused, key, clitext.Params{clitext.ParamServer: refused.Server, clitext.ParamKey: refused.Subject})
	}
}

func choosing(key clitext.Key, param string, choices clitext.Choices) answer {
	return func(voice speaker, refused *mcpregistry.RefusedError) error {
		return voice.failure(refused, key, clitext.Params{param: refused.Subject, clitext.ParamChoices: choices})
	}
}

func notifying(key clitext.Key, code contracts.Code) answer {
	return func(voice speaker, refused *mcpregistry.RefusedError) error {
		return clitext.RefuseNamed(voice.messages, refused, key, code, refused.Subject)
	}
}

func askingForTrust(_ speaker, refused *mcpregistry.RefusedError) error {
	return &trackedImportError{from: refused.Subject, cause: refused}
}

func blamingSignIn(voice speaker, refused *mcpregistry.RefusedError) error {
	return voice.failure(refused, connectKey(refused.Cause), clitext.Params{})
}

func blamingDeclaration(voice speaker, refused *mcpregistry.RefusedError) error {
	key, params, ok := declarationPhrase(refused.Cause)
	if !ok {
		return voice.failure(refused, clitext.MCPErrVault, nil)
	}
	return voice.failure(refused, key, params)
}

func blamingDocument(voice speaker, refused *mcpregistry.RefusedError) error {
	if key, params, ok := declarationPhrase(refused.Cause); ok {
		return voice.failure(refused, key, params)
	}
	if key, params, ok := clitext.PayloadProblem(refused.Cause); ok {
		return voice.failure(refused, key, params)
	}
	return voice.failure(refused, clitext.MCPErrImportParse, clitext.Params{clitext.ParamFrom: refused.Subject})
}

func declarationPhrase(cause error) (clitext.Key, clitext.Params, bool) {
	if invalid, ok := errors.AsType[*mcp.InvalidNameError](cause); ok {
		return clitext.MCPErrName, clitext.Params{clitext.ParamName: invalid.Name}, true
	}
	if invalid, ok := errors.AsType[*mcp.InvalidEnvKeyError](cause); ok {
		key, params := envKeyPhrase(invalid)
		return key, params, true
	}
	if missing, ok := errors.AsType[*mcp.MissingEnvError](cause); ok {
		return clitext.MCPErrEnvMissing, clitext.Params{clitext.ParamServer: missing.Server, clitext.ParamKey: missing.Key}, true
	}
	return "", nil, false
}

func envKeyPhrase(invalid *mcp.InvalidEnvKeyError) (clitext.Key, clitext.Params) {
	params := clitext.Params{clitext.ParamServer: invalid.Server, clitext.ParamKey: invalid.Key}
	switch invalid.Reason {
	case mcp.EnvKeyEmpty:
		return clitext.MCPErrEnvEmpty, clitext.Params{clitext.ParamServer: invalid.Server}
	case mcp.EnvKeyNUL:
		return clitext.MCPErrEnvNUL, clitext.Params{clitext.ParamServer: invalid.Server}
	case mcp.EnvKeyEquals:
		return clitext.MCPErrEnvEquals, params
	case mcp.EnvKeyNewline:
		return clitext.MCPErrEnvNewline, params
	case mcp.EnvKeyVault:
		return clitext.MCPErrEnvVault, params
	}
	return clitext.MCPErrVault, nil
}
