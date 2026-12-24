package projectscmd

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

const (
	paramAbbrev     = "abbrev"
	paramHost       = "host"
	paramKind       = "kind"
	paramMember     = "member"
	paramName       = "name"
	paramProject    = "project"
	paramRef        = "ref"
	paramRepo       = "repo"
	paramRole       = "role"
	paramVisibility = "visibility"

	fieldToken = "token"
)

func allowed[W ~string](words []W) clitext.Params {
	return clitext.Params{clitext.ParamAllowed: clitext.JoinWords(words, ", ")}
}

func (c commands) invalid(field, value string, hint clitext.Key, params clitext.Params) error {
	return &cli.InvalidValueError{Field: field, Value: value, Hint: c.text(hint, params)}
}

func (c commands) filled(input contracts.Input, field string, hint clitext.Key) (string, error) {
	value := input.Get(field)
	if strings.TrimSpace(value) == "" {
		return "", c.invalid(field, value, hint, nil)
	}
	return value, nil
}

func (c commands) directoryName(input contracts.Input, field string, hint clitext.Key) (string, error) {
	name := input.Get(field)
	if !projects.ValidName(name) {
		return "", c.invalid(field, name, hint, nil)
	}
	return name, nil
}

func (c commands) token(input contracts.Input) (string, error) {
	token := cli.FirstOperand("", input.Rest)
	if token == "" {
		return "", c.invalid(fieldToken, "", clitext.ProjectHintToken, nil)
	}
	return token, nil
}

func (c commands) abbrev(input contracts.Input) (projects.Abbrev, error) {
	text := input.Get(paramAbbrev)
	abbrev, err := projects.ParseAbbrev(text)
	if err != nil {
		return projects.Abbrev{}, c.invalid(paramAbbrev, text, clitext.ProjectHintAbbrev, nil)
	}
	return abbrev, nil
}

func (c commands) role(input contracts.Input) (projects.Role, error) {
	text := input.Get(paramRole)
	role, err := projects.ParseRole(text)
	if err != nil {
		return "", c.invalid(paramRole, text, clitext.ProjectHintRole, allowed(projects.Roles()))
	}
	return role, nil
}

func (c commands) visibility(input contracts.Input) (projects.Visibility, error) {
	text := input.Get(paramVisibility)
	visibility, err := projects.ParseVisibility(text)
	if err != nil {
		return "", c.invalid(paramVisibility, text, clitext.ProjectHintVisibility, allowed(projects.Visibilities()))
	}
	return visibility, nil
}

func (c commands) elementKind(input contracts.Input) (projects.ElementKind, error) {
	text := input.Get(paramKind)
	kind, err := projects.ParseElementKind(text)
	if err != nil {
		return "", c.invalid(paramKind, text, clitext.ProjectHintElementKind, allowed(projects.ElementKinds()))
	}
	return kind, nil
}
