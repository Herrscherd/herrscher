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

// Notice returns the notice that asks to read the file, then to trust it.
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
	if refused.Refusal == mcpregistry.RefusedImportTracked {
		return &trackedImportError{from: refused.Subject, cause: refused}
	}
	if key, code, ok := headerPhrase(refused.Refusal); ok {
		return clitext.RefuseNamed(messages, refused, key, code, refused.Subject)
	}
	key, params := phraseOf(refused)
	if key == "" {
		return err
	}
	return messages.Failure(lang, refused, key, clitext.Printable(params))
}

func headerPhrase(refusal mcpregistry.Refusal) (clitext.Key, contracts.Code, bool) {
	switch refusal {
	case mcpregistry.RefusedCaller:
		return clitext.McpHeaderUnauthenticated, contracts.CodeMCPHeaderUnauthenticated, true
	case mcpregistry.RefusedHeaders:
		return clitext.McpHeaderNotYours, contracts.CodeMCPHeaderNotYours, true
	case mcpregistry.RefusedHeadersProvider:
		return clitext.McpHeaderUnavailable, contracts.CodeMCPHeaderUnavailable, true
	case mcpregistry.RefusedHeadersTransport:
		return clitext.McpHeaderInsecure, contracts.CodeMCPHeaderInsecure, true
	}
	return "", 0, false
}

func phraseOf(refused *mcpregistry.RefusedError) (clitext.Key, clitext.Params) {
	switch refused.Refusal {
	case mcpregistry.RefusedConnect:
		return connectKey(refused.Cause), clitext.Params{}
	case mcpregistry.RefusedTransport:
		return clitext.MCPErrTransport, clitext.Params{clitext.ParamTransport: refused.Subject, clitext.ParamChoices: clitext.Choices(mcp.Transports())}
	case mcpregistry.RefusedToolRule:
		return clitext.MCPErrToolRule, clitext.Params{clitext.ParamRule: refused.Subject, clitext.ParamChoices: clitext.Choices(ToolRuleNames())}
	case mcpregistry.RefusedEnvKey, mcpregistry.RefusedVault, mcpregistry.RefusedImportParse:
		return causePhrase(refused)
	}
	if key, ok := variablePhrases()[refused.Refusal]; ok {
		return key, clitext.Params{clitext.ParamServer: refused.Server, clitext.ParamKey: refused.Subject}
	}
	phrase, ok := subjectPhrases()[refused.Refusal]
	if !ok {
		return "", nil
	}
	if phrase.subject == "" {
		return phrase.key, nil
	}
	return phrase.key, clitext.Params{phrase.subject: refused.Subject}
}

func variablePhrases() map[mcpregistry.Refusal]clitext.Key {
	return map[mcpregistry.Refusal]clitext.Key{
		mcpregistry.RefusedEnvNewline: clitext.MCPErrEnvValueNewline,
		mcpregistry.RefusedEnvNUL:     clitext.MCPErrEnvValueNUL,
		mcpregistry.RefusedEnvShort:   clitext.MCPErrEnvShort,
	}
}

type subjectPhrase struct {
	key     clitext.Key
	subject string
}

func subjectPhrases() map[mcpregistry.Refusal]subjectPhrase {
	return map[mcpregistry.Refusal]subjectPhrase{
		mcpregistry.RefusedNoName:         {key: clitext.MCPErrNoName},
		mcpregistry.RefusedName:           {key: clitext.MCPErrName, subject: clitext.ParamName},
		mcpregistry.RefusedUnknown:        {key: clitext.MCPErrUnknown, subject: clitext.ParamName},
		mcpregistry.RefusedExists:         {key: clitext.MCPErrExists, subject: clitext.ParamName},
		mcpregistry.RefusedDisabled:       {key: clitext.MCPErrDisabled, subject: clitext.ParamName},
		mcpregistry.RefusedTarget:         {key: clitext.MCPErrTarget},
		mcpregistry.RefusedNoTool:         {key: clitext.MCPErrNoTool},
		mcpregistry.RefusedTool:           {key: clitext.MCPErrTool, subject: clitext.ParamTool},
		mcpregistry.RefusedTargets:        {key: clitext.MCPErrScope},
		mcpregistry.RefusedImportRead:     {key: clitext.MCPErrImportRead, subject: clitext.ParamFrom},
		mcpregistry.RefusedImportLink:     {key: clitext.MCPErrImportLink, subject: clitext.ParamFrom},
		mcpregistry.RefusedImportNotFile:  {key: clitext.MCPErrImportNotFile, subject: clitext.ParamFrom},
		mcpregistry.RefusedImportTooLarge: {key: clitext.MCPErrImportTooLarge, subject: clitext.ParamFrom},
		mcpregistry.RefusedForget:         {key: clitext.MCPErrForget, subject: clitext.ParamName},
		mcpregistry.RefusedNotRemote:      {key: clitext.MCPErrConnectNotRemote, subject: clitext.ParamName},
		mcpregistry.RefusedOtherOwner:     {key: clitext.MCPErrConnectOtherOwner, subject: clitext.ParamName},
		mcpregistry.RefusedSignInExpired:  {key: clitext.MCPErrOAuthExpired, subject: clitext.ParamName},
		mcpregistry.RefusedProvider:       {key: clitext.MCPErrOAuthUnavailable, subject: clitext.ParamName},
	}
}

func causePhrase(refused *mcpregistry.RefusedError) (clitext.Key, clitext.Params) {
	if invalid, ok := errors.AsType[*mcp.InvalidNameError](refused.Cause); ok {
		return clitext.MCPErrName, clitext.Params{clitext.ParamName: invalid.Name}
	}
	if invalid, ok := errors.AsType[*mcp.InvalidEnvKeyError](refused.Cause); ok {
		return envKeyPhrase(invalid)
	}
	if missing, ok := errors.AsType[*mcp.MissingEnvError](refused.Cause); ok {
		return clitext.MCPErrEnvMissing, clitext.Params{clitext.ParamServer: missing.Server, clitext.ParamKey: missing.Key}
	}
	if refused.Refusal != mcpregistry.RefusedImportParse {
		return clitext.MCPErrVault, nil
	}
	if key, params, ok := clitext.PayloadProblem(refused.Cause); ok {
		return key, params
	}
	return clitext.MCPErrImportParse, clitext.Params{clitext.ParamFrom: refused.Subject}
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
