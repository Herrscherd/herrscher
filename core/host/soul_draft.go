package host

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/singleturn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
)

type soulDrafter struct {
	turns   *singleturn.Asker
	store   *state.State
	partDir string
	day     func(countSubscriptions bool) (float64, error)
	log     *slog.Logger
}

func (d soulDrafter) Draft(ctx context.Context, prompt string) (string, error) {
	if err := d.checkDay(); err != nil {
		return "", err
	}
	answer, err := d.turns.Ask(ctx, singleturn.Turn{Prompt: prompt, Timeout: agent.SoulDraftTimeout, Scratch: true})
	d.record(ctx, answer)
	if errors.Is(err, singleturn.ErrNoBackend) {
		return "", backends.ErrNone
	}
	return answer.Text, err
}

func (d soulDrafter) checkDay() error {
	defaults := d.store.ExecutionDefaults()
	if defaults.DayCost <= 0 {
		return nil
	}
	spent, err := d.day(defaults.Subscriptions)
	if err != nil {
		d.log.Warn("day cost cap checked on a partial usage ledger", "err", err)
	}
	return agent.CheckSoulDay(defaults.DayCost, spent)
}

func (d soulDrafter) record(ctx context.Context, answer singleturn.Answer) {
	records, err := usage.OfTurn("", time.Now(), "", answer.Spent, nil, nil)
	if err != nil {
		d.log.Warn("soul draft usage not fully kept", "err", err)
	}
	if len(records) == 0 {
		return
	}
	owner := usage.Owner{Vendor: answer.Vendor}
	owner.Own(records)
	ledger := usage.Ledger{Dir: statedir.UsageIn(d.partDir), Now: time.Now, Log: d.log}
	if err := ledger.Append(context.WithoutCancel(ctx), records); err != nil {
		d.log.Warn("soul draft usage not written", "err", err)
	}
}
