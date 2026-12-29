// Package checkpointcmd declares the commands over the checkpoints of a session: it reads their arguments, asks the desk,
// and renders what it answers.
package checkpointcmd

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	paramName  = "name"
	paramTo    = "to"
	paramWhat  = "what"
	paramAlias = "as"
)

var errPosition = localized.NewSentinel(clitext.HostFaultCheckpointNumber, "checkpoint number must be a positive integer")

// Needs is what the commands ask of their host. Language tells the language of a session, RewindLimit bounds a rewind,
// and ForkLimit the start of a fork.
type Needs struct {
	Messages    *clitext.Messages
	Desk        *rewind.Desk
	Language    func(session string) i18n.Language
	RewindLimit time.Duration
	ForkLimit   time.Duration
}

type commands struct {
	Needs
}

// SessionCommands returns the commands that list the checkpoints of a session and bring it back to one.
func SessionCommands(needs Needs) ([]command.Command, error) {
	shared := commands{needs}
	var failures []error
	name := func(verb string) command.Name { return cli.TreeName(verb, &failures) }
	declared := []command.Command{
		command.Leaf(name("checkpoints"), contracts.EffectRead, shared.list).
			Role(contracts.RoleViewer).Sessions(command.SessionReads).Stewards(command.SessionAll).
			SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true),
		command.Leaf(name("rewind"), contracts.EffectAdmin, shared.rewind).Bound(needs.RewindLimit).
			Access(authz.SessionResource).Role(contracts.RoleOperator).Sessions(command.SessionAsks).Stewards(command.SessionAll).
			SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true).
			ValueParam(paramTo, clitext.CmdParamSessionRewindTo, true).
			ValueParam(paramWhat, clitext.CmdParamSessionRewindWhat, true),
		command.Leaf(name("undo"), contracts.EffectAdmin, shared.undo).
			Access(authz.SessionResource).Role(contracts.RoleOperator).Sessions(command.SessionAsks).Stewards(command.SessionAll).
			SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true),
		command.Leaf(name("fork"), contracts.EffectWrite, shared.fork).Bound(needs.ForkLimit).Reconciled(false).
			Access(authz.SessionResource).Role(contracts.RoleOperator).Sessions(command.SessionAsks).Stewards(command.SessionAll).
			SessionParam(paramName).Param(paramName, clitext.CmdParamSessionForkName, true).
			ValueParam(paramTo, clitext.CmdParamSessionRewindTo, true).
			ValueParam(paramAlias, clitext.CmdParamSessionForkAs, false),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return declared, nil
}

func (c commands) list(ctx context.Context, input command.Input) (contracts.Result, error) {
	session := input.Get(paramName)
	points, err := c.Desk.Points(ctx, session)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(listing{views: viewsOf(points), language: c.Language(session)}), nil
}

func (c commands) rewind(ctx context.Context, input command.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.RewindLimit)
	defer cancel()
	session := input.Get(paramName)
	position, err := c.position(input)
	if err != nil {
		return contracts.Result{}, err
	}
	scope, err := c.scope(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := c.Desk.Rewind(ctx, session, position, scope); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.Messages.For(c.Language(session)).Text(clitext.HostCheckpointRewound, clitext.Params{
		clitext.ParamName:     session,
		clitext.ParamPosition: strconv.Itoa(position),
		clitext.ParamWhat:     string(scope),
	})), nil
}

func (c commands) undo(ctx context.Context, input command.Input) (contracts.Result, error) {
	session := input.Get(paramName)
	if err := c.Desk.Undo(ctx, session); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.Messages.For(c.Language(session)).Text(clitext.HostCheckpointUndone, clitext.Params{clitext.ParamName: session})), nil
}

func (c commands) fork(ctx context.Context, input command.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.ForkLimit)
	defer cancel()
	position, err := c.position(input)
	if err != nil {
		return contracts.Result{}, err
	}
	source := input.Get(paramName)
	name, err := c.Desk.Fork(ctx, source, position, input.Get(paramAlias))
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(forked{Checkpoint: position, From: source, Name: name}), nil
}

func (c commands) position(input command.Input) (int, error) {
	raw := input.Get(paramTo)
	position, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || position < 1 {
		return 0, c.Messages.CausedFailure(i18n.English, errPosition, clitext.CheckpointIndex, clitext.Params{clitext.ParamGot: raw})
	}
	return position, nil
}

func (c commands) scope(input command.Input) (rewind.Scope, error) {
	scope, err := rewind.ParseScope(input.Get(paramWhat))
	if err != nil {
		return "", c.Messages.Failure(i18n.English, err, clitext.HostFaultWhatInvalid, clitext.Params{clitext.ParamChoices: clitext.Choices(ScopeNames())})
	}
	return scope, nil
}

// ScopeNames lists what a rewind brings back, as the command line names it.
func ScopeNames() []string {
	scopes := rewind.Scopes()
	names := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		names = append(names, string(scope))
	}
	return names
}
