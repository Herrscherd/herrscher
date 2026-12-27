package host

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/core/termpaint"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	quotaWatchEvery = 5 * time.Minute
	skillWatchEvery = 5 * time.Minute
	skillWatchLimit = 500
)

type fleetWatch interface {
	run(ctx context.Context)
}

func startFleetWatches(ctx context.Context, watches ...fleetWatch) func() {
	watchCtx, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	for _, watch := range watches {
		running.Go(func() { watch.run(watchCtx) })
	}
	return func() {
		stop()
		running.Wait()
	}
}

func everyUntilDone(ctx context.Context, every time.Duration, step func(context.Context)) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			step(ctx)
		}
	}
}

func (n *sessionNotices) fleet(notice contracts.Notice) {
	n.emit("", contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}

type quotaWatch struct {
	read    func(ctx context.Context) []usage.AccountLimits
	notices *sessionNotices
	alarm   *usage.QuotaAlarm
}

func newQuotaWatch(read func(ctx context.Context) []usage.AccountLimits, notices *sessionNotices) *quotaWatch {
	return &quotaWatch{read: read, notices: notices, alarm: usage.NewQuotaAlarm()}
}

func (w *quotaWatch) run(ctx context.Context) {
	everyUntilDone(ctx, quotaWatchEvery, func(ctx context.Context) {
		w.observe(w.read(ctx))
	})
}

func (w *quotaWatch) observe(readings []usage.AccountLimits) {
	for _, low := range w.alarm.Ring(readings) {
		w.notices.fleet(quotaNotice(low))
	}
}

func quotaNotice(low usage.LowQuota) contracts.Notice {
	account := low.Account
	if account == "" {
		account = low.Vendor
	}
	return contracts.Notice{Code: contracts.CodeQuotaLow, Args: []contracts.Arg{
		contracts.Text("Backend", low.Vendor),
		contracts.Text("Account", account),
		contracts.Text("Percent", strconv.Itoa(int(low.UsedPercent))),
	}}
}

type skillWatch struct {
	memories memorylink.Source
	notices  *sessionNotices
	seen     map[string]struct{}
	primed   bool
}

func newSkillWatch(memories memorylink.Source, notices *sessionNotices) *skillWatch {
	return &skillWatch{memories: memories, notices: notices, seen: make(map[string]struct{})}
}

func (w *skillWatch) run(ctx context.Context) {
	if !w.step(ctx) {
		return
	}
	everyUntilDone(ctx, skillWatchEvery, func(ctx context.Context) { w.step(ctx) })
}

func (w *skillWatch) step(ctx context.Context) bool {
	hits, err := w.search(ctx)
	if err == nil {
		w.observe(hits)
		return true
	}
	if ctx.Err() == nil {
		slog.Warn("skill watch search failed", "err", err)
	}
	return !errors.Is(err, memorylink.ErrNoPlugin)
}

func (w *skillWatch) search(ctx context.Context) ([]contracts.Node, error) {
	mem, release, err := w.memories.Borrow(ctx)
	if err != nil {
		return nil, err
	}
	defer obs.CloseRead(release)
	return mem.Search(ctx, contracts.Query{Kinds: []contracts.NodeKind{contracts.KindSkill}, Limit: skillWatchLimit})
}

func (w *skillWatch) observe(hits []contracts.Node) {
	if !w.primed {
		w.primed = true
		for _, hit := range hits {
			w.seen[hit.Key] = struct{}{}
		}
		return
	}
	for _, hit := range hits {
		if _, known := w.seen[hit.Key]; known {
			continue
		}
		w.seen[hit.Key] = struct{}{}
		if skills.StateOf(hit) != contracts.StateActive || hit.Meta[contracts.MetaApproved] != "" {
			continue
		}
		w.notices.fleet(contracts.Notice{Code: contracts.CodeSkillPending, Args: []contracts.Arg{contracts.Text("Key", hit.Key)}})
	}
}

func checksRedNotice(name string, pull contracts.PullRequest, red ciloop.Red) contracts.Notice {
	args := []contracts.Arg{
		contracts.Text(clitext.ParamName, name),
		contracts.Text(clitext.ParamNumber, strconv.Itoa(pull.Ref.Number())),
	}
	if red.Check != "" {
		args = append(args, contracts.Text(clitext.ParamCheck, termpaint.Escape(red.Check).String()))
	}
	if red.Counted {
		args = append(args, contracts.Text(clitext.ParamFailed, strconv.Itoa(red.Failed)), contracts.Text(clitext.ParamTotal, strconv.Itoa(red.Total)))
	}
	return contracts.Notice{Code: contracts.CodeSessionChecksRed, Args: args}
}
