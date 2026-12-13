package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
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
	errWatchBadHistory  = errors.New("session watch --history needs a number of turns")
	errWatchConflict    = errors.New("session watch takes one of --since, --since-turn and --history")
	errWatchUnknownTurn = errors.New("session watch --since-turn names no turn of the session")
)

type historyLine struct {
	Type string            `json:"t"`
	Turn sessionturns.Turn `json:"turn"`
}

type turnSelector func([]sessionturns.Turn) ([]sessionturns.Turn, error)

func (o *watchOptions) conflicts() bool {
	given := 0
	for _, value := range []string{o.since, o.history, o.sinceTurn} {
		if value != "" {
			given++
		}
	}
	return given > 1
}

func (o *watchOptions) replays() bool {
	return o.history != "" || o.sinceTurn != ""
}

func (o *watchOptions) turnSelector() (turnSelector, error) {
	if o.history == "" {
		sinceTurn := o.sinceTurn
		return func(turns []sessionturns.Turn) ([]sessionturns.Turn, error) {
			after, found := sessionturns.After(turns, sinceTurn)
			if !found {
				return nil, errWatchUnknownTurn
			}
			return sessionturns.Settled(after), nil
		}, nil
	}
	count, err := strconv.Atoi(o.history)
	if err != nil || count < 1 {
		return nil, errWatchBadHistory
	}
	return func(turns []sessionturns.Turn) ([]sessionturns.Turn, error) {
		return lastSettled(turns, count), nil
	}, nil
}

func lastSettled(turns []sessionturns.Turn, count int) []sessionturns.Turn {
	settled := sessionturns.Settled(turns)
	if len(settled) > count {
		return settled[len(settled)-count:]
	}
	return settled
}

func historyReplay(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, lang i18n.Language, opts watchOptions, selector turnSelector) func() ([]sessionturns.Turn, error) {
	return func() ([]sessionturns.Turn, error) {
		turns, err := fetchTurns(ctx, layout, messages, hostMessages, opts.name)
		if err != nil {
			return nil, err
		}
		picked, err := selector(turns)
		if errors.Is(err, errWatchUnknownTurn) {
			return nil, renderError(messages, lang, errWatchUnknownTurn, clitext.SessionWatchUnknownTurn, clitext.Params{clitext.ParamArg: strconv.Quote(opts.sinceTurn)})
		}
		return picked, err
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
	res, dispatchErr := reg.Dispatch(ctx, []string{verbSession, sessionHistoryVerb, argName, name, argJSON})
	payload, err := cli.Render(messages, res, dispatchErr, langs.Client)
	if err != nil {
		return nil, err
	}
	var turns []sessionturns.Turn
	if err := json.Unmarshal([]byte(payload), &turns); err != nil {
		return nil, err
	}
	return turns, nil
}

func (f *sessionFollow) replay() error {
	turns, err := f.history()
	f.history = nil
	if err != nil {
		return err
	}
	for index := range turns {
		f.hide(turns[index].TurnID)
		if err := f.view.history(turns[index]); err != nil {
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
	return event.TurnID != "" && f.hidden[event.TurnID]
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
