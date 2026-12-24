package mcpcmd

import (
	"encoding/json"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/redact"
)

func (c commands) declarationOf(input contracts.Input) (mcpregistry.Declaration, error) {
	declared := mcpregistry.Declaration{
		Name:      serverOf(input),
		Transport: trimmed(input, paramTransport),
		Command:   trimmed(input, paramCommand),
		URL:       trimmed(input, paramURL),
	}
	if err := decode(input.Get(paramArgs), &declared.Args); err != nil {
		return mcpregistry.Declaration{}, c.fail(nil, clitext.MCPErrArgs, nil)
	}
	if err := decode(input.Get(paramEnv), &declared.Env); err != nil {
		redacted := redact.JSONError(err)
		key, params, _ := clitext.PayloadProblem(redacted)
		return mcpregistry.Declaration{}, c.fail(redacted, key, params)
	}
	return declared, nil
}

func (c commands) fail(cause error, key clitext.Key, params clitext.Params) error {
	return c.Messages.Failure(i18n.Resolve(c.Lang()), cause, key, params)
}

func decode(raw string, into any) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return json.Unmarshal([]byte(raw), into)
}
