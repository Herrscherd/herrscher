package host

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/skills"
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
	messages *clitext.Messages
	notices  *sessionNotices
	seen     map[string]struct{}
	primed   bool
}

func newSkillWatch(messages *clitext.Messages, notices *sessionNotices) *skillWatch {
	return &skillWatch{messages: messages, notices: notices, seen: make(map[string]struct{})}
}

func (w *skillWatch) run(ctx context.Context) {
	mem, err := buildFirstMemory(ctx, w.messages)
	if err != nil {
		slog.Warn("skill watch not started, no memory plugin", "err", err)
		return
	}
	defer func() { obs.LogCleanup(mem.Close()) }()
	w.watch(ctx, mem)
}

func (w *skillWatch) watch(ctx context.Context, mem contracts.Memory) {
	w.step(ctx, mem)
	everyUntilDone(ctx, skillWatchEvery, func(ctx context.Context) {
		w.step(ctx, mem)
	})
}

func (w *skillWatch) step(ctx context.Context, mem contracts.Memory) {
	hits, err := mem.Search(ctx, contracts.Query{Kinds: []contracts.NodeKind{contracts.KindSkill}, Limit: skillWatchLimit})
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("skill watch search failed", "err", err)
		}
		return
	}
	w.observe(hits)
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

func checksRedNotice(name string, pull contracts.PullRequest) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSessionChecksRed, Args: []contracts.Arg{
		contracts.Text("Name", name),
		contracts.Text("Number", strconv.Itoa(pull.Ref.Number())),
	}}
}
