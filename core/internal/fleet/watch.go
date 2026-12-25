package fleet

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const watchEvery = 5 * time.Minute

// WatchStore is where the watch reads the hosts and records which ones answer.
type WatchStore interface {
	SnapshotHosts() []Host
	HostGenerations() map[string]uint64
	UpdateHostAt(name string, generation uint64, change func(*Host) error) (Host, error)
}

// Watch asks every host whether it answers, and tells when one stops.
type Watch struct {
	hosts    WatchStore
	answers  func(ctx context.Context, host Host) bool
	offline  func(name string)
	mu       sync.Mutex
	memories map[string]memory
}

type memory struct {
	generation uint64
	seenUp     bool
	observedAt time.Time
}

// NewWatch returns a watch of the hosts in store. It asks answers about each one and calls offline with the name of a host that stopped.
func NewWatch(store WatchStore, answers func(ctx context.Context, host Host) bool, offline func(name string)) *Watch {
	return &Watch{hosts: store, answers: answers, offline: offline, memories: make(map[string]memory)}
}

// Run makes a round at once, then one every five minutes until ctx ends.
func (w *Watch) Run(ctx context.Context) {
	ticker := time.NewTicker(watchEvery)
	defer ticker.Stop()
	for {
		w.Round(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Round asks each host once and records its answer.
func (w *Watch) Round(ctx context.Context) {
	generations := w.hosts.HostGenerations()
	hosts := w.hosts.SnapshotHosts()
	w.forgetAbsent(hosts)
	for index := range hosts {
		if ctx.Err() != nil {
			return
		}
		w.check(ctx, &hosts[index], generations[hosts[index].Name])
	}
}

func (w *Watch) forgetAbsent(hosts []Host) {
	listed := make(map[string]struct{}, len(hosts))
	for index := range hosts {
		listed[hosts[index].Name] = struct{}{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for name := range w.memories {
		if _, ok := listed[name]; !ok {
			delete(w.memories, name)
		}
	}
}

func (w *Watch) check(ctx context.Context, host *Host, generation uint64) {
	started := time.Now()
	askCtx, cancel := context.WithTimeout(ctx, reachLimit)
	defer cancel()
	reachable := w.answers(askCtx, *host)
	if ctx.Err() != nil {
		return
	}
	var stopped bool
	_, err := w.hosts.UpdateHostAt(host.Name, generation, func(current *Host) error {
		stopped = w.stops(generation, current, reachable, started)
		current.Reachable, current.ReachableAt = &reachable, &started
		return nil
	})
	if errors.Is(err, ErrReplaced) || errors.Is(err, ErrUnknown) {
		return
	}
	if err != nil {
		slog.Warn("host reachability not recorded", "host", host.Name, "err", err)
	}
	if stopped {
		w.offline(host.Name)
	}
}

func (w *Watch) stops(generation uint64, current *Host, reachable bool, observedAt time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	last := w.memories[current.Name]
	if last.generation != generation {
		last = memory{generation: generation}
	}
	seenUp := last.seenUp || recordedUpSince(current, last.observedAt)
	w.memories[current.Name] = memory{generation: generation, seenUp: reachable, observedAt: observedAt}
	return !reachable && seenUp
}

func recordedUpSince(host *Host, since time.Time) bool {
	return host.Reachable != nil && *host.Reachable && host.ReachableAt != nil && host.ReachableAt.After(since)
}
