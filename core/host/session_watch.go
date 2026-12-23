package host

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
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

const sessionWatchVerb = "watch"

// ParseSessionFollow analyses the arguments of session watch and attach against the declaration of the watch command, without any daemon state.
func ParseSessionFollow(messages *clitext.Messages, args []string) (contracts.Input, error) {
	name, err := contracts.ParseName(sessionWatchVerb)
	if err != nil {
		return contracts.Input{}, err
	}
	leaf := sessionWatchLeaf(name, parseOnlyRun)
	input, err := parseFamilyLeaf(messages, nsSession, sessionWatchVerb, leaf, args)
	if _, named := input.Lookup(paramName); named || len(input.Rest) == 0 {
		return input, err
	}
	input, err = parseFamilyLeaf(messages, nsSession, sessionWatchVerb, leaf, slices.Concat(args, cli.FlagArg(paramName, input.Rest[0])))
	input.Rest = input.Rest[1:]
	return input, err
}

func parseFamilyLeaf(messages *clitext.Messages, family, verb string, leaf contracts.LeafNode, args []string) (contracts.Input, error) {
	name, err := contracts.ParseName(family)
	if err != nil {
		return contracts.Input{}, err
	}
	_, input, err := cli.ParseNode(messages, contracts.Family(name, contracts.RoleViewer, leaf), slices.Concat([]string{family, verb}, args))
	return input, err
}

func parseOnlyRun(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.Result{}, nil
}

var errSessionWatchLocalOnly = localized.NewSentinel(clitext.HostFaultSessionWatchLocalOnly, "session watch --history and --since-turn replay the transcript: run them from the local CLI, the daemon only follows live events")

func sessionWatchRun(messages *hostMessages, store *state.State, journal *eventJournal) func(context.Context, contracts.Input) (contracts.Result, error) {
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
	return contracts.Leaf(path, contracts.EffectRead, run).Access(sessionResource).Identified(true).Announced(false).SessionParam(paramName).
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
	return manager.SessionSlug(name)
}

func journaledEvents(messages *hostMessages, store *state.State, journal *eventJournal, raw, rawSince string) ([]wireEvent, error) {
	name := SessionSlug(raw)
	if _, ok := store.FindSession(name); !ok {
		return nil, &NotFoundError{Kind: kindSession, Name: name}
	}
	cursor := EventCursor{Session: name}
	if rawSince != "" {
		after, err := strconv.ParseUint(rawSince, 10, 64)
		if err != nil {
			return nil, wrapHost(messages, err, msgSessionSince, map[string]any{"Raw": rawSince})
		}
		cursor.Since = &after
	}
	return journal.catchUp(cursor, journal.current()), nil
}
