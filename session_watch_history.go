package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/sessionturns"
)

const (
	argHistory         = "--history"
	argSinceTurn       = "--since-turn"
	sessionHistoryVerb = "history"
	watchLineHistory   = "history"
)

var (
	errWatchBadHistory    = errors.New("session watch --history needs a number of turns")
	errWatchConflict      = errors.New("session watch takes one of --since, --since-turn and --history")
	errWatchEmptyValue    = errors.New("session watch flag needs a value")
	errWatchRunningTurn   = errors.New("session watch --since-turn names the running turn")
	errWatchBadTranscript = errors.New("session watch could not read the session transcript")
	errWatchUnknownTurn   = errors.New("session watch --since-turn names no turn of the session")
)

type historyLine struct {
	Type string            `json:"t"`
	Turn sessionturns.Turn `json:"turn"`
}

type replayPlan struct {
	shown       []sessionturns.Turn
	hidden      []string
	settledTail bool
}

type turnSelector func([]sessionturns.Turn) (replayPlan, error)

func (o *watchOptions) conflicts() bool {
	given := 0
	for _, value := range []*string{o.since, o.history, o.sinceTurn} {
		if value != nil {
			given++
		}
	}
	return given > 1
}

func (o *watchOptions) replays() bool {
	return o.history != nil || o.sinceTurn != nil
}

func (o *watchOptions) turnSelector() (turnSelector, error) {
	if o.history == nil {
		sinceTurn := *o.sinceTurn
		return func(turns []sessionturns.Turn) (replayPlan, error) {
			after, err := finishedAfter(turns, sinceTurn)
			if err != nil {
				return replayPlan{}, err
			}
			return planReplay(turns, sessionturns.Settled(after)), nil
		}, nil
	}
	count, err := strconv.Atoi(*o.history)
	if err != nil || count < 1 {
		return nil, errWatchBadHistory
	}
	return func(turns []sessionturns.Turn) (replayPlan, error) {
		return planReplay(turns, lastSettled(turns, count)), nil
	}, nil
}

func finishedAfter(turns []sessionturns.Turn, id string) ([]sessionturns.Turn, error) {
	index := slices.IndexFunc(turns, func(turn sessionturns.Turn) bool { return turn.TurnID == id })
	switch {
	case index < 0:
		return nil, errWatchUnknownTurn
	case !turns[index].Finished:
		return nil, errWatchRunningTurn
	}
	return turns[index+1:], nil
}

func planReplay(turns, shown []sessionturns.Turn) replayPlan {
	settled := sessionturns.Settled(turns)
	hidden := make([]string, 0, len(settled))
	for index := range settled {
		hidden = append(hidden, settled[index].TurnID)
	}
	settledTail := len(turns) > 0 && turns[len(turns)-1].Finished
	return replayPlan{shown: shown, hidden: hidden, settledTail: settledTail}
}

func lastSettled(turns []sessionturns.Turn, count int) []sessionturns.Turn {
	settled := sessionturns.Settled(turns)
	if len(settled) > count {
		return settled[len(settled)-count:]
	}
	return settled
}

func historyReplay(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, lang i18n.Language, opts watchOptions, selector turnSelector) func() (replayPlan, error) {
	return func() (replayPlan, error) {
		turns, err := fetchTurns(ctx, layout, messages, hostMessages, opts.name)
		if err != nil {
			return replayPlan{}, err
		}
		plan, err := selector(turns)
		switch {
		case errors.Is(err, errWatchUnknownTurn):
			return replayPlan{}, renderError(messages, lang, errWatchUnknownTurn, clitext.SessionWatchUnknownTurn, clitext.Params{clitext.ParamArg: strconv.Quote(*opts.sinceTurn)})
		case errors.Is(err, errWatchRunningTurn):
			return replayPlan{}, renderError(messages, lang, errWatchRunningTurn, clitext.SessionWatchRunningTurn, clitext.Params{clitext.ParamArg: strconv.Quote(*opts.sinceTurn)})
		}
		return plan, err
	}
}

func fetchTurns(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, name string) ([]sessionturns.Turn, error) {
	cfg, langs, err := loadOperator(messages, hostMessages)
	if err != nil {
		return nil, err
	}
	reg, err := newOperatorRegistry(ctx, layout, messages, hostMessages, cfg, langs.Client, false)
	if err != nil {
		return nil, err
	}
	res, dispatchErr := reg.Dispatch(host.WithLocalOperator(ctx), []string{verbSession, sessionHistoryVerb, argName, name, argJSON})
	payload, err := cli.Render(messages, res, dispatchErr, true, langs.Client)
	if err != nil {
		return nil, err
	}
	var turns []sessionturns.Turn
	if err := json.Unmarshal([]byte(payload), &turns); err != nil {
		return nil, renderError(messages, langs.Client, fmt.Errorf("%w: %w", errWatchBadTranscript, err), clitext.SessionWatchBadTranscript, nil)
	}
	return turns, nil
}

func (f *sessionFollow) replay() error {
	plan, err := f.history()
	f.history = nil
	if err != nil {
		return err
	}
	for _, turnID := range plan.hidden {
		f.hide(turnID)
	}
	f.muteUntagged = plan.settledTail
	for index := range plan.shown {
		if err := f.view.history(plan.shown[index]); err != nil {
			return err
		}
	}
	return nil
}

func (f *sessionFollow) hide(turnID string) {
	if f.hidden == nil {
		f.hidden = make(map[string]bool)
	}
	f.hidden[turnID] = true
}

func (f *sessionFollow) hides(event *host.DaemonEvent) bool {
	if event.T == eventwire.EventHuman {
		f.muteUntagged = false
	}
	if event.TurnID == "" {
		return f.muteUntagged && event.T != eventwire.EventClosed
	}
	return f.hidden[event.TurnID]
}

func (p *watchView) history(turn sessionturns.Turn) error {
	if p.asJSON {
		line, err := json.Marshal(historyLine{Type: watchLineHistory, Turn: turn})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(p.out, "%s\n", line)
		return err
	}
	rendered, err := sessionturns.RenderTurn(p.texter, p.lang, turn)
	if err != nil {
		return err
	}
	if p.midLine {
		if err := p.raw("\n"); err != nil {
			return err
		}
	}
	return p.raw(rendered)
}

func (p *watchView) texter(key clitext.Key, params clitext.Params) (string, error) {
	return p.messages.Text(p.lang, key, params)
}
