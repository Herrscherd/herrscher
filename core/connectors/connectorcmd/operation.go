package connectorcmd

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

func (c *Commands) operationOf(path []string) (connector.OperationSpec, bool) {
	if len(path) != commandWords {
		return connector.OperationSpec{}, false
	}
	return c.connector().Operation(path[1])
}

func (c *Commands) request(spec connector.OperationSpec, input command.Input) (connectors.Request, error) {
	request := connectors.Request{Operation: spec.Name, Paths: make(map[string]string), Values: make(map[string]string), Local: make(map[string]string)}
	rest := input.Rest
	for _, param := range spec.Params {
		if param.Role != connector.ParamTarget && param.Role != connector.ParamScopedPath {
			continue
		}
		value, flagged := input.Lookup(param.Name)
		if !flagged && len(rest) > 0 {
			value, rest = rest[0], rest[1:]
		}
		if param.Role == connector.ParamTarget {
			request.Target = strings.TrimSpace(value)
		} else {
			request.Paths[param.Name] = value
		}
	}
	if len(rest) > 0 {
		return connectors.Request{}, errMixedForms
	}
	if request.Target == "" {
		return connectors.Request{}, connectors.ErrNameMissing
	}
	for _, param := range spec.Params {
		value, given := input.Lookup(param.Name)
		switch {
		case !given:
		case param.Role == connector.ParamValue:
			request.Values[param.Name] = value
		case param.Role == connector.ParamLocalSource, param.Role == connector.ParamLocalSink:
			request.Local[param.Name] = value
		}
	}
	return request, nil
}

func (c *Commands) subjectArgs(spec connector.OperationSpec, request connectors.Request) map[string]string {
	args := make(map[string]string)
	for _, param := range spec.Params {
		switch param.Role {
		case connector.ParamTarget:
			args[param.Name] = request.Target
		case connector.ParamScopedPath:
			args[param.Name] = request.Paths[param.Name]
		case connector.ParamValue:
			if value, given := request.Values[param.Name]; given {
				args[param.Name] = value
			}
		case connector.ParamLocalSource, connector.ParamLocalSink:
			if value, given := request.Local[param.Name]; given {
				args[param.Name] = value
			}
		}
	}
	return args
}

func (c *Commands) runOperation(ctx context.Context, spec connector.OperationSpec, input command.Input) (contracts.Result, error) {
	request, err := c.request(spec, input)
	if err != nil {
		return contracts.Result{}, err
	}
	caller, err := c.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	if len(request.Local) > 0 {
		if caller, err = c.localCaller(ctx); err != nil {
			return contracts.Result{}, err
		}
	}
	return c.execute(ctx, spec, request, caller)
}

func (c *Commands) caller(ctx context.Context) (connectors.Caller, error) {
	return c.needs.Callers.Caller(authz.PrincipalFrom(ctx))
}

func (c *Commands) sessionCaller(session string) (connectors.Caller, error) {
	return c.needs.Callers.Caller(authz.SessionPrincipal(session))
}

func (c *Commands) localCaller(ctx context.Context) (connectors.Caller, error) {
	principal := authz.PrincipalFrom(ctx)
	if principal.Session == "" && principal.ID != authz.LocalPrincipal {
		return connectors.Caller{}, errLocalForbidden
	}
	return c.caller(ctx)
}

func (c *Commands) execute(ctx context.Context, spec connector.OperationSpec, request connectors.Request, caller connectors.Caller) (contracts.Result, error) {
	result, err := c.needs.Service.Run(ctx, caller, request)
	if err != nil {
		return contracts.Result{}, c.runFailure(ctx, caller, request.Target, err)
	}
	return c.render(ctx, spec, request, result)
}

func (c *Commands) runFailure(ctx context.Context, caller connectors.Caller, target string, err error) error {
	if connectors.NeedsReconnect(err) {
		c.tellReconnect(ctx, caller.Session, target)
	}
	return c.localizedFailure(ctx, err)
}

func (c *Commands) localizedFailure(ctx context.Context, err error) error {
	lang := i18n.Resolve(c.language(ctx))
	if journal, journaled := errors.AsType[*connectors.JournalError](err); journaled {
		return c.needs.Messages.CausedFailure(lang, journal.Cause, journal.Key(), nil)
	}
	if stalled, found := errors.AsType[*connectors.ForgetStalledError](err); found {
		failure := c.needs.Messages.CausedFailure(lang, stalled.Cause, clitext.HostFaultConnectorForgetStalled, nil)
		return cli.Phrase(failure.Error(), err)
	}
	var keyed localized.Keyed
	if !errors.As(err, &keyed) {
		return err
	}
	key := keyed.MessageKey()
	params := keyed.MessageParams()
	if _, textErr := c.needs.Messages.Text(lang, key, params); textErr != nil {
		return err
	}
	return c.needs.Messages.Failure(lang, err, key, params)
}

func (c *Commands) tellReconnect(ctx context.Context, session, target string) {
	instance := connectors.Instance{Name: target}
	if found, err := c.needs.Service.Catalog().Find(target); err == nil {
		instance.Kind = found.Kind
	}
	c.needs.Reconnect(context.WithoutCancel(ctx), session, instance)
}

func firstScopedPath(spec connector.OperationSpec, result connectors.Result) string {
	for _, param := range spec.Params {
		if param.Role == connector.ParamScopedPath {
			return result.Paths[param.Name].String()
		}
	}
	return ""
}

func (c *Commands) render(ctx context.Context, spec connector.OperationSpec, request connectors.Request, result connectors.Result) (contracts.Result, error) {
	path := firstScopedPath(spec, result)
	switch {
	case result.Copied:
		params := clitext.Params{clitext.ParamBytes: result.Bytes, clitext.ParamInstance: request.Target, clitext.ParamPath: path, clitext.ParamTo: localOf(spec, request, connector.ParamLocalSink)}
		return contracts.DataResult(c.text(ctx, clitext.HostConnectorCopied, params)), nil
	case result.Sent:
		return contracts.DataResult(c.text(ctx, clitext.HostConnectorWrote, clitext.Params{clitext.ParamBytes: result.Bytes, clitext.ParamInstance: request.Target, clitext.ParamPath: path})), nil
	case result.Inline:
		return contracts.DataResult(result.Text), nil
	case result.Data != nil:
		lang := c.language(ctx)
		return cli.Rendered(result.Data, func(*clitext.Messages, i18n.Language) (string, error) {
			view := connector.TextView{Target: result.Target, Paths: result.Paths, Data: result.Data, Meta: result.Meta, Text: c.needs.Messages.External(lang)}
			text, err := c.connector().Text(spec.Name, view)
			if errors.Is(err, connector.ErrNoText) {
				return string(result.Data), nil
			}
			return text, err
		}), nil
	}
	return contracts.DataResult(c.text(ctx, clitext.HostConnectorDone, clitext.Params{clitext.ParamFamily: c.family, clitext.ParamOperation: spec.Name, clitext.ParamInstance: request.Target})), nil
}

func localOf(spec connector.OperationSpec, request connectors.Request, role connector.ParamRole) string {
	for _, param := range spec.Params {
		if param.Role == role {
			return request.Local[param.Name]
		}
	}
	return ""
}
