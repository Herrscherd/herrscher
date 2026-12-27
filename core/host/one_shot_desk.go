package host

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/session/oneshot"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

const oneShotLimit = oneshot.MaxTimeout + oneshot.ConsolidationTimeout + 2*oneshot.JoinGrace + persistWriteGrace

type seedCommandForwarder func(context.Context, string, []string) (string, bool, error)

type oneShotDesk struct {
	sessions *sessionTable
	store    *state.State
	layout   RuntimeLayout
	instID   string
	forward  func() seedCommandForwarder
	models   *modelcatalog.Discovery
	ledger   usageLedger
}

func (d oneShotDesk) needs() sessioncmd.SeedNeeds {
	return sessioncmd.SeedNeeds{Messages: d.sessions.messages, Limit: oneShotLimit, Getenv: os.Getenv, Ask: d.Ask}
}

func (d oneShotDesk) Ask(ctx context.Context, asked sessioncmd.OneShot) (string, error) {
	if forward := d.forward(); forward != nil {
		if reply, handled, err := forward(ctx, daemonlink.CommandTarget(d.layout, d.instID), asked.Argv()); handled {
			return reply, err
		}
	}
	runtime := oneShotSeedRuntimeFrom(ctx, d.sessions)
	runtime.timeout = asked.Timeout
	if runtime.localRun {
		runtime.models = d.models
		runtime.warnings = d.ledger.warnings
		runtime.recordUsage = d.ledger.oneShotRecorder(runtime)
	}
	return runOneShotSeedIDWithRuntime(ctx, d.store, asked.Session, asked.Task, asked.TurnID, runtime)
}

func (d oneShotDesk) brief(ctx context.Context, session, task string) (string, error) {
	return d.Ask(ctx, sessioncmd.OneShot{Session: session, Task: task, TurnID: turn.NewID(), Timeout: handoffBriefWait})
}
