package sessioncmd

import (
	"context"
	"encoding/json"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/localized"
)

// VerbWatch is the verb that reads the events of a session as they come.
const VerbWatch = "watch"

const verbAttach = "attach"

// Parameter names of the commands that follow the events of a session.
const (
	WatchName      = paramName
	WatchSince     = paramSince
	WatchHistory   = "history"
	WatchSinceTurn = "since-turn"
)

var errReplayIsLocal = localized.NewSentinel(clitext.SessionWatchLocalOnly, "session watch --history and --since-turn replay the transcript: run them from the local CLI, the daemon only follows live events")

// Events reads the live events the daemon keeps of its sessions.
type Events interface {
	Current() uint64
	CatchUp(cursor protocol.EventCursor, upTo uint64) []contracts.EventFrame
}

// WatchNeeds is what the commands that follow a session ask of their host.
type WatchNeeds struct {
	Messages *clitext.Messages
	Recorded func(name string) bool
	Events   Events
}

// Watch returns the command that reads the live events of a session.
func Watch(name func(verb string) command.Name, needs WatchNeeds) command.LeafNode {
	return watchLeaf(name(VerbWatch), needs.read)
}

// Attach returns the command that reads the same events for the operator, under a name of its own.
func Attach(name func(verb string) command.Name, needs WatchNeeds) command.LeafNode {
	return followLeaf(name(verbAttach), needs.read).Role(contracts.RoleOperator)
}

// ParseWatch reads the arguments of session watch and attach against the declaration of the watch command, and runs nothing.
func ParseWatch(messages *clitext.Messages, family string, args []string) (command.Input, error) {
	name, err := command.ParseName(VerbWatch)
	if err != nil {
		return command.Input{}, err
	}
	input, err := cli.ParseLeaf(messages, family, VerbWatch, watchLeaf(name, cli.ParseOnly), args)
	if len(input.Rest) > 0 && input.Rest[0] == input.Get(WatchName) {
		input.Rest = input.Rest[1:]
	}
	return input, err
}

func watchLeaf(path command.Name, run func(context.Context, command.Input) (contracts.Result, error)) command.LeafNode {
	return followLeaf(path, run).Role(contracts.RoleViewer).Sessions(command.SessionAll)
}

func followLeaf(path command.Name, run func(context.Context, command.Input) (contracts.Result, error)) command.LeafNode {
	return command.Leaf(path, contracts.EffectRead, run).Access(authz.SessionResource).Identified(true).Announced(false).SessionParam(WatchName).
		Param(WatchName, clitext.CmdParamSessionName, true).
		ValueParam(WatchSince, clitext.CmdParamSessionWatchSince, false).
		ValueParam(WatchHistory, clitext.CmdParamSessionWatchHistory, false).
		ValueParam(WatchSinceTurn, clitext.CmdParamSessionWatchSinceTurn, false)
}

func (n WatchNeeds) read(_ context.Context, input command.Input) (contracts.Result, error) {
	if replayRequested(input) {
		return contracts.Result{}, errReplayIsLocal
	}
	name := slug.Of(input.Get(WatchName))
	if !n.Recorded(name) {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	cursor := protocol.EventCursor{Session: name}
	if since := input.Get(WatchSince); since != "" {
		after, err := strconv.ParseUint(since, 10, 64)
		if err != nil {
			return contracts.Result{}, n.Messages.CausedFailure(i18n.English, err, clitext.SessionSince, clitext.Params{clitext.ParamRaw: since})
		}
		cursor.Since = &after
	}
	encoded, err := json.Marshal(n.Events.CatchUp(cursor, n.Events.Current()))
	return contracts.DataResult(string(encoded)), err
}

func replayRequested(input command.Input) bool {
	_, history := input.Lookup(WatchHistory)
	_, sinceTurn := input.Lookup(WatchSinceTurn)
	return history || sinceTurn
}
