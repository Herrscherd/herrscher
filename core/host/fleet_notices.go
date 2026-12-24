package host

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	hostWatchEvery      = 5 * time.Minute
	hostWatchReachLimit = hostCheckReachLimit
	quotaWatchEvery     = 5 * time.Minute
	quotaLowPercent     = 90
	skillWatchEvery     = 5 * time.Minute
	skillWatchLimit     = 500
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

type hostReach func(ctx context.Context, host state.Host) bool

type hostMemory struct {
	generation uint64
	seenUp     bool
	observedAt time.Time
}

type hostWatch struct {
	store   *state.State
	reach   hostReach
	notices *sessionNotices
	mu      sync.Mutex
	hosts   map[string]hostMemory
}

func newHostWatch(store *state.State, reach hostReach, notices *sessionNotices) *hostWatch {
	return &hostWatch{store: store, reach: reach, notices: notices, hosts: make(map[string]hostMemory)}
}

func (w *hostWatch) run(ctx context.Context) {
	w.round(ctx)
	everyUntilDone(ctx, hostWatchEvery, w.round)
}

func (w *hostWatch) round(ctx context.Context) {
	generations := w.store.HostGenerations()
	hosts := w.store.SnapshotHosts()
	w.forgetAbsent(hosts)
	for index := range hosts {
		if ctx.Err() != nil {
			return
		}
		w.check(ctx, &hosts[index], generations[hosts[index].Name])
	}
}

func (w *hostWatch) forgetAbsent(hosts []state.Host) {
	listed := make(map[string]struct{}, len(hosts))
	for index := range hosts {
		listed[hosts[index].Name] = struct{}{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for name := range w.hosts {
		if _, ok := listed[name]; !ok {
			delete(w.hosts, name)
		}
	}
}

func (w *hostWatch) transition(name string, generation uint64, current *state.Host, reachable bool, measuredAt time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	memory := w.hosts[name]
	if memory.generation != generation {
		memory = hostMemory{generation: generation}
	}
	seenUp := memory.seenUp || storeSaysUpSince(current, memory.observedAt)
	w.hosts[name] = hostMemory{generation: generation, seenUp: reachable, observedAt: measuredAt}
	return !reachable && seenUp
}

func (w *hostWatch) check(ctx context.Context, host *state.Host, generation uint64) {
	started := time.Now()
	probeCtx, cancel := context.WithTimeout(ctx, hostWatchReachLimit)
	defer cancel()
	reachable := w.reach(probeCtx, *host)
	if ctx.Err() != nil {
		return
	}
	var announce bool
	_, err := w.store.UpdateHostAt(host.Name, generation, func(current *state.Host) error {
		announce = w.transition(host.Name, generation, current, reachable, started)
		current.Reachable, current.ReachableAt = &reachable, &started
		return nil
	})
	if errors.Is(err, state.ErrHostReplaced) || errors.Is(err, state.ErrUnknownHost) {
		return
	}
	if err != nil {
		slog.Warn("host reachability not recorded", "host", host.Name, "err", err)
	}
	if announce {
		w.notices.fleet(hostOfflineNotice(host.Name))
	}
}

func hostOfflineNotice(name string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeHostOffline, Args: []contracts.Arg{contracts.Text("Host", name)}}
}

func storeSaysUpSince(host *state.Host, since time.Time) bool {
	return host.Reachable != nil && *host.Reachable && host.ReachableAt != nil && host.ReachableAt.After(since)
}

func hostReachability(messages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion) hostReach {
	return func(ctx context.Context, host state.Host) bool {
		run, err := runnerFor(messages, lang, warn, layout, sshVersion, host)
		if err != nil {
			return false
		}
		_, err = capture(ctx, run, valueTrue)
		return err == nil
	}
}

type quotaKey struct {
	vendor  string
	account string
	window  contracts.LimitWindow
	scope   string
}

type quotaWatch struct {
	read      func(ctx context.Context) []usage.AccountLimits
	notices   *sessionNotices
	announced map[quotaKey]time.Time
}

func newQuotaWatch(read func(ctx context.Context) []usage.AccountLimits, notices *sessionNotices) *quotaWatch {
	return &quotaWatch{read: read, notices: notices, announced: make(map[quotaKey]time.Time)}
}

func (w *quotaWatch) run(ctx context.Context) {
	everyUntilDone(ctx, quotaWatchEvery, func(ctx context.Context) {
		w.observe(w.read(ctx))
	})
}

func (w *quotaWatch) observe(readings []usage.AccountLimits) {
	for index := range readings {
		reading := &readings[index]
		if reading.Status != usage.LimitsReady {
			continue
		}
		for _, limit := range reading.Limits {
			if limit.UsedPercent < quotaLowPercent {
				continue
			}
			key := quotaKey{vendor: reading.Vendor, account: reading.Account, window: limit.Window, scope: limit.Scope}
			if last, seen := w.announced[key]; seen && last.Equal(limit.ResetsAt) {
				continue
			}
			w.announced[key] = limit.ResetsAt
			w.notices.fleet(quotaNotice(reading, limit))
		}
	}
}

func quotaNotice(reading *usage.AccountLimits, limit contracts.Limit) contracts.Notice {
	account := reading.Account
	if account == "" {
		account = reading.Vendor
	}
	return contracts.Notice{Code: contracts.CodeQuotaLow, Args: []contracts.Arg{
		contracts.Text("Backend", reading.Vendor),
		contracts.Text("Account", account),
		contracts.Text("Percent", strconv.Itoa(int(limit.UsedPercent))),
	}}
}

func (s *usageSource) readLimits(ctx context.Context) []usage.AccountLimits {
	return s.limits.Read(ctx, s.targets(usageQuery{}))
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
		if skillStateOf(hit) != contracts.StateActive || hit.Meta[contracts.MetaApproved] != "" {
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
