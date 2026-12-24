package connectorcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

// Subject returns what an approval names for the command at path, and false when the command keeps its own words.
func (c *Commands) Subject(path []string, input contracts.Input) (string, bool) {
	if spec, ok := c.operationOf(path); ok {
		request, err := c.request(spec, input)
		if err != nil {
			return "", false
		}
		words, err := c.connector().Subject(spec.Name, c.subjectArgs(spec, request))
		if err != nil {
			return "", false
		}
		return cli.CommandLine(words), true
	}
	verb, ok := c.ownVerb(path)
	if !ok || (verb != VerbGrant && verb != verbRemove) {
		return "", false
	}
	instance, err := c.instanceOf(input)
	if err != nil {
		return "", false
	}
	words := []string{c.family, verb, instance}
	for _, flag := range []string{paramAgent, paramAccess} {
		if value, given := input.Lookup(flag); given {
			words = append(words, "--"+flag, value)
		}
	}
	return cli.CommandLine(words), true
}

func (c *Commands) instanceOf(input contracts.Input) (string, error) {
	rest := input.Rest
	instance, flagged := input.Lookup(c.family)
	if !flagged && len(rest) > 0 {
		instance, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 {
		return "", errMixedForms
	}
	instance = strings.TrimSpace(instance)
	if instance == "" {
		return "", connectors.ErrNameMissing
	}
	return instance, nil
}

// Guard refuses a session the command at path before anyone is asked to approve it.
func (c *Commands) Guard(ctx context.Context, session string, path []string, input contracts.Input, args []string) error {
	if verb, own := c.ownVerb(path); own && verb == VerbAdd {
		return c.guardAdd(ctx, session, input, args)
	}
	spec, operation := c.operationOf(path)
	if !operation {
		return nil
	}
	if spec.Proposable {
		return &ProposeOnlyError{Reason: c.text(ctx, clitext.HostFaultConnectorCreateFromSession, clitext.Params{clitext.ParamOperation: spec.Name})}
	}
	request, err := c.request(spec, input)
	if err != nil {
		return err
	}
	caller, err := c.sessionCaller(session)
	if err != nil {
		return err
	}
	return c.needs.Service.Admit(ctx, caller, request)
}
