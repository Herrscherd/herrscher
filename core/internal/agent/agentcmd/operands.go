package agentcmd

import (
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	paramBackend = "backend"
	paramCommand = "cmd"
	paramHost    = "host"
	paramMCP     = "mcp"
	paramName    = "name"
	paramNewName = "new-name"
	paramRule    = "rule"
	paramSoul    = "soul"
	paramTags    = "tags"
	paramValue   = "value"

	nameHint = "use letters, digits, - or _ (max 64)"
)

var (
	errMissingName     = localized.NewSentinel(clitext.HostErrMissingName, "missing name")
	errMissingNewName  = localized.NewSentinel(clitext.HostErrMissingNewName, "missing new name")
	errMissingSoul     = localized.NewSentinel(clitext.HostErrMissingSoul, "missing soul")
	errMCPRemoved      = localized.NewSentinel(clitext.HostErrAgentMCPRemoved, "agent create no longer takes --mcp")
	errOperandConflict = localized.NewSentinel(clitext.HostErrOperandConflict, "the operand was given twice with different values")
)

func namedAgent(input contracts.Input) (string, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return "", errMissingName
	}
	return slug.Of(name), nil
}

func operandAt(input contracts.Input, flag string, index int) (string, bool, error) {
	flagged, hasFlag := input.Lookup(flag)
	if index >= len(input.Rest) {
		return flagged, hasFlag, nil
	}
	positional := input.Rest[index]
	if hasFlag && flagged != positional {
		return "", false, errOperandConflict
	}
	return positional, true, nil
}

func operandName(input contracts.Input) (string, error) {
	text, given, err := operandAt(input, paramName, 0)
	if err != nil {
		return "", err
	}
	if !given {
		return "", errMissingName
	}
	return text, nil
}

func operandAgent(input contracts.Input) (string, error) {
	text, err := operandName(input)
	if err != nil {
		return "", err
	}
	return slug.Of(text), nil
}

func newAgent(input contracts.Input) (agent.CreateSpec, error) {
	text, err := operandName(input)
	if err != nil {
		return agent.CreateSpec{}, err
	}
	name := slug.Of(text)
	if name == "" {
		return agent.CreateSpec{}, &cli.InvalidValueError{Field: paramName, Value: text, Hint: nameHint}
	}
	if servers, _ := input.Lookup(paramMCP); strings.TrimSpace(servers) != "" {
		return agent.CreateSpec{}, errMCPRemoved
	}
	soul, _ := input.Lookup(paramSoul)
	backend, _ := input.Lookup(paramBackend)
	command, _ := input.Lookup(paramCommand)
	host, _ := input.Lookup(paramHost)
	tags, _ := input.Lookup(paramTags)
	return agent.CreateSpec{
		Name:    name,
		Soul:    soul,
		Backend: backend,
		Cmd:     command,
		Host:    strings.TrimSpace(host),
		Tags:    strings.Fields(strings.ReplaceAll(tags, ",", " ")),
	}, nil
}

type replyOperands struct {
	name     string
	rule     string
	channels []string
}

func readReplyOperands(input contracts.Input) (replyOperands, error) {
	rest := slices.Clone(input.Rest)
	name, given := input.Lookup(paramName)
	if !given {
		if len(rest) == 0 {
			return replyOperands{}, errMissingName
		}
		name, rest = rest[0], rest[1:]
	}
	rule, given := input.Lookup(paramRule)
	if !given && len(rest) > 0 {
		rule, rest = rest[0], rest[1:]
	}
	return replyOperands{name: slug.Of(name), rule: rule, channels: rest}, nil
}

func givenCaps(input contracts.Input) map[agent.Cap]string {
	given := make(map[agent.Cap]string)
	for _, limit := range []agent.Cap{agent.CapMemoryRecall, agent.CapSkillsMenu, agent.CapSkillsExpansion, agent.CapSessionCost} {
		if text, found := input.Lookup(string(limit)); found {
			given[limit] = text
		}
	}
	return given
}
