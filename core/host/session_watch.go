package host

import (
	"context"
	"encoding/json"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	paramSince     = "since"
	paramHistory   = "history"
	paramSinceTurn = "since-turn"
)

// Parameter names of the session watch and attach commands, read by their client parser.
const (
	SessionWatchParamName      = paramName
	SessionWatchParamSince     = paramSince
	SessionWatchParamHistory   = paramHistory
	SessionWatchParamSinceTurn = paramSinceTurn
)

// ParseSessionFollow analyses the arguments of session watch and attach against the declaration of the watch command, without any daemon state.
func ParseSessionFollow(messages *clitext.Messages, args []string) (contracts.Input, error) {
	name, err := contracts.ParseName(verbWatch)
	if err != nil {
		return contracts.Input{}, err
	}
	input, err := cli.ParseLeaf(messages, nsSession, verbWatch, sessionWatchLeaf(name, cli.ParseOnly), args)
	if len(input.Rest) > 0 && input.Rest[0] == input.Get(paramName) {
		input.Rest = input.Rest[1:]
	}
	return input, err
}

var errSessionWatchLocalOnly = localized.NewSentinel(clitext.HostFaultSessionWatchLocalOnly, "session watch --history and --since-turn replay the transcript: run them from the local CLI, the daemon only follows live events")

func sessionWatchRun(messages *clitext.Messages, store *state.State, journal *eventjournal.Journal) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		if replayRequested(input) {
			return contracts.Result{}, errSessionWatchLocalOnly
		}
		events, err := journaledEvents(messages, store, journal, input.Get(paramName), input.Get(paramSince))
		if err != nil {
			return contracts.Result{}, err
		}
		b, err := json.Marshal(events)
		return contracts.DataResult(string(b)), err
	}
}

func watchLeaf(path contracts.Name, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	return contracts.Leaf(path, contracts.EffectRead, run).Access(authz.SessionResource).Identified(true).Announced(false).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramSince, clitext.CmdParamSessionWatchSince, false).
		ValueParam(paramHistory, clitext.CmdParamSessionWatchHistory, false).
		ValueParam(paramSinceTurn, clitext.CmdParamSessionWatchSinceTurn, false)
}

func replayRequested(input contracts.Input) bool {
	_, history := input.Lookup(paramHistory)
	_, sinceTurn := input.Lookup(paramSinceTurn)
	return history || sinceTurn
}

// SessionSlug is the name the daemon files a session under when it is created or looked up from name.
func SessionSlug(name string) string {
	return slug.Of(name)
}

func journaledEvents(messages *clitext.Messages, store *state.State, journal *eventjournal.Journal, raw, rawSince string) ([]protocol.EventFrame, error) {
	name := SessionSlug(raw)
	if _, ok := store.FindSession(name); !ok {
		return nil, &NotFoundError{Kind: kindSession, Name: name}
	}
	cursor := protocol.EventCursor{Session: name}
	if rawSince != "" {
		after, err := strconv.ParseUint(rawSince, 10, 64)
		if err != nil {
			return nil, messages.CausedFailure(i18n.English, err, clitext.SessionSince, map[string]any{"Raw": rawSince})
		}
		cursor.Since = &after
	}
	return journal.CatchUp(cursor, journal.Current()), nil
}
