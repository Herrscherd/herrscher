package sessioncmd

import (
	"context"
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

const (
	paramInstruction = "instruction"
	paramValue       = "value"
)

// SteerNeeds is what the commands that act on a session while it runs ask of the daemon.
type SteerNeeds struct {
	Messages    *clitext.Messages
	Language    func() i18n.Language
	Recorded    func(name string) bool
	Live        *live.Table
	RunsGateway func(kind string) bool
}

// Interrupt returns the command that cancels the turn in flight.
func Interrupt(name func(verb string) contracts.Name, needs SteerNeeds) contracts.LeafNode {
	return contracts.Leaf(name("interrupt"), contracts.EffectWrite, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		session := input.Get(paramName)
		if !needs.Live.Interrupt(session) {
			return contracts.Result{}, &live.NoTurnError{Name: session}
		}
		return contracts.DataResult(needs.Messages.For(needs.Language()).Text(clitext.SessionInterrupted, clitext.Params{clitext.ParamName: session})), nil
	}).Role(contracts.RoleOperator).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).Access(authz.SessionResource).
		Lifecycle(true).Unnamed(true).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

// Compact returns the command that has a session summarise its conversation now.
func Compact(name func(verb string) contracts.Name, needs SteerNeeds) contracts.LeafNode {
	return contracts.Leaf(name("compact"), contracts.EffectWrite, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(needs.compact(ctx, input))
	}).Bound(bridgecall.HistoryWait+bridgecall.CompactionWait).Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
		Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramInstruction, clitext.CmdParamSessionCompactInstruction, false).
		Param(paramOrigin, clitext.CmdParamSessionSendOrigin, false)
}

func (needs SteerNeeds) compact(ctx context.Context, input contracts.Input) (string, error) {
	name, instruction := input.Get(paramName), input.Get(paramInstruction)
	session, err := needs.running(name)
	if err != nil {
		return "", err
	}
	if err := session.Compaction.Supported(); err != nil {
		return "", err
	}
	origin, err := originOf(ctx, needs.RunsGateway, input.Get(paramOrigin))
	if err != nil {
		return "", err
	}
	merged, err := session.Compaction.Request(instruction, func() bool {
		return session.Backlog.Send(backlog.Item{Event: contracts.Event{T: eventwire.EventCompactNow}, Origin: origin}) == nil
	})
	if err != nil || !merged {
		return "", err
	}
	return needs.mergedCompaction(name, instruction), nil
}

func (needs SteerNeeds) mergedCompaction(name, instruction string) string {
	var key clitext.Key = clitext.SessionCompactMergedKept
	if instruction != "" {
		key = clitext.SessionCompactMergedReplaced
	}
	return needs.Messages.For(needs.Language()).Text(key, clitext.Params{clitext.ParamName: name})
}

// Context returns the command that measures what fills the context of a session.
func Context(name contracts.Name, needs SteerNeeds) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(needs.contextSizes(ctx, input.Get(paramName)))
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func (needs SteerNeeds) contextSizes(ctx context.Context, name string) (string, error) {
	session, err := needs.running(name)
	if err != nil {
		return "", err
	}
	sizes, err := session.Bridge.Sizes(ctx)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(sizes)
	return string(encoded), err
}

func (needs SteerNeeds) running(name string) (*live.Session, error) {
	if !needs.Recorded(name) {
		return nil, &roster.NotFoundError{Name: name}
	}
	session := needs.Live.Lookup(name)
	if session == nil {
		return nil, &live.NotRunningError{Name: name}
	}
	return session, nil
}

// PickNeeds is what the command that makes a choice asks of the daemon. Answer reports whether the choice answered a request, and Choose gives it to the session.
type PickNeeds struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Answer   func(ctx context.Context, name, value string) (bool, error)
	Choose   func(name, value string) bool
}

// Pick returns the command that makes a choice that a session waits for.
func Pick(name func(verb string) contracts.Name, needs PickNeeds) contracts.LeafNode {
	return contracts.Leaf(name("pick"), contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		session, value := input.Get(paramName), input.Get(paramValue)
		answered, err := needs.Answer(ctx, session, value)
		if err != nil {
			return contracts.Result{}, err
		}
		if !answered && !needs.Choose(session, value) {
			return contracts.Result{}, &live.ChoiceRefusedError{Name: session}
		}
		return contracts.DataResult(needs.Messages.For(needs.Language()).Text(clitext.SessionPicked, clitext.Params{clitext.ParamName: session})), nil
	}).Answers(true).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramValue, clitext.CmdParamSessionPickValue, true)
}
