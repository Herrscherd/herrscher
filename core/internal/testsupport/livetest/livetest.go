// Package livetest builds running sessions for the tests of the commands that act on them.
package livetest

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
)

const (
	queueCapacity = 8
	wireCapacity  = 32
)

type neverQuiet struct{}

func (neverQuiet) Active() bool                      { return false }
func (neverQuiet) Holds(contracts.Notice, bool) bool { return false }
func (neverQuiet) HoldsEvent(contracts.Event) bool   { return false }
func (neverQuiet) Arm(func())                        {}

type uncounted struct{}

func (uncounted) TurnStarted()   {}
func (uncounted) TurnCompleted() {}
func (uncounted) TurnAbandoned() {}

// Session returns a session named name that has not read its queue yet, changed by configure.
func Session(name string, configure func(*live.Needs)) *live.Session {
	log := slog.New(slog.DiscardHandler)
	needs := live.Needs{
		Name:        name,
		Incarnation: "run-1",
		Link:        bridgelink.New(make(chan contracts.Event, wireCapacity), make(chan contracts.Event, wireCapacity)),
		Messages:    clitext.NewMessages(),
		Operator:    func() i18n.Language { return i18n.English },
		ErrorText:   func(_ i18n.Language, err error) string { return err.Error() },
		Publish:     func(contracts.Event) {},
		Quiet:       neverQuiet{},
		Files:       outfiles.NewBox(outfiles.Needs{Log: log}),
		Capacity:    queueCapacity,
		Patience:    time.Second,
		DayCap:      func() {},
		Allowance:   func() turn.Allowance { return turn.Allowance{} },
		Compaction: live.Compaction{
			Policy:  &compaction.Policy{},
			Percent: func() int { return 0 },
			Model:   func() compaction.Model { return compaction.Model{} },
			Record:  func(context.Context, []compaction.StageRun) {},
		},
		Book:     record.New(record.Needs{Now: time.Now, Log: log}),
		Identify: func() string { return "turn-1" },
		Counters: uncounted{},
		Warn:     func(i18n.Language, error, clitext.Key, clitext.Params) {},
		Now:      time.Now,
		After:    time.After,
		Log:      log,
	}
	configure(&needs)
	return live.New(needs)
}

// Table returns a table where the sessions run.
func Table(sessions ...*live.Session) *live.Table {
	table := &live.Table{}
	for _, session := range sessions {
		table.Register(session)
	}
	return table
}
