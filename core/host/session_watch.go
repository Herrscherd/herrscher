package host

import (
	"context"
	"encoding/json"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declare"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	paramSince     = "since"
	paramHistory   = "history"
	paramSinceTurn = "since-turn"
)

var errSessionWatchLocalOnly = localized.NewSentinel(clitext.HostFaultSessionWatchLocalOnly, "session watch --history and --since-turn replay the transcript: run them from the local CLI, the daemon only follows live events")

func sessionWatchVerb(messages *hostMessages, store *state.State, journal *eventJournal) contracts.Cmd {
	return watchVerb(contracts.New(nsSession, "watch"), clitext.CmdHelpSessionWatch, messages, store, journal)
}

func attachVerb(messages *hostMessages, store *state.State, journal *eventJournal) contracts.Cmd {
	return watchVerb(contracts.New("attach"), clitext.CmdHelpAttach, messages, store, journal)
}

func watchVerb(builder *contracts.Builder, help string, messages *hostMessages, store *state.State, journal *eventJournal) contracts.Cmd {
	return declare.Cmd(builder.
		Access(nsSession, contracts.LevelRead).
		Help(help).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramSince, clitext.CmdParamSessionWatchSince, false).
		ValueParam(paramHistory, clitext.CmdParamSessionWatchHistory, false).
		ValueParam(paramSinceTurn, clitext.CmdParamSessionWatchSinceTurn, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			if replayRequested(input) {
				return contracts.Result{}, errSessionWatchLocalOnly
			}
			events, err := journaledEvents(messages, store, journal, input.Get(paramName), input.Get(paramSince))
			if err != nil {
				return contracts.Result{}, err
			}
			b, err := json.Marshal(events)
			return contracts.DataResult(string(b)), err
		}))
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
