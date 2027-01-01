package sessioncmd

import (
	"context"
	"encoding/json"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/oneshot"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
)

const (
	verbSeed     = "seed"
	paramTask    = "task"
	paramTurnID  = "turn-id"
	paramTimeout = "timeout"
)

// OneShot is a task given to a session for a single turn.
type OneShot struct {
	Session string
	Task    string
	TurnID  string
	Timeout time.Duration
}

// Argv returns the command line that asks another process for the same turn.
func (o OneShot) Argv() []string {
	argv := append([]string{familySession, verbSeed, flagMark + paramName, o.Session}, cli.FlagArg(paramTask, o.Task)...)
	argv = append(argv, flagMark+paramTurnID, o.TurnID)
	if o.Timeout > 0 {
		argv = append(argv, flagMark+paramTimeout, o.Timeout.String())
	}
	return argv
}

// SeedNeeds is what the command that runs a session for one turn asks of the daemon.
type SeedNeeds struct {
	Messages *clitext.Messages
	Limit    time.Duration
	Getenv   func(string) string
	Ask      func(ctx context.Context, asked OneShot) (string, error)
}

// Seed returns the command that gives a session one task and answers its reply.
func Seed(name func(verb string) command.Name, needs SeedNeeds) command.LeafNode {
	return command.Leaf(name(verbSeed), contracts.EffectSend, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		bounded, cancel := context.WithTimeout(ctx, needs.Limit)
		defer cancel()
		return needs.seed(bounded, input)
	}).Bound(needs.Limit).Reconciled(false).Daemon(command.DaemonNone).Sessions(command.SessionAll).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramTask, clitext.CmdParamSessionSeedTask, true).
		ValueParam(paramTurnID, clitext.CmdParamSessionSeedTurnID, false).
		ValueParam(paramTimeout, clitext.CmdParamSessionSeedTimeout, false)
}

func (needs SeedNeeds) seed(ctx context.Context, input command.Input) (contracts.Result, error) {
	turnID, err := turnIDOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	timeout, err := oneshot.ParseTimeout(input.Get(paramTimeout), needs.Getenv, needs.Messages)
	if err != nil {
		return contracts.Result{}, err
	}
	asked := OneShot{Session: input.Get(paramName), Task: input.Get(paramTask), TurnID: turnID, Timeout: timeout}
	reply, err := needs.Ask(ctx, asked)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(seedReply{session: asked.Session, text: reply}), nil
}

func turnIDOf(input command.Input) (string, error) {
	supplied, given := input.Lookup(paramTurnID)
	if !given {
		return turn.NewID(), nil
	}
	return turn.ParseID(supplied)
}

type seedReply struct {
	session string
	text    string
}

func (r seedReply) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{familySession: r.session, "reply": r.text})
}

func (r seedReply) RenderText(*clitext.Messages, i18n.Language) (string, error) {
	return r.text, nil
}
