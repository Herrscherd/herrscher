package connectors

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// SyncBusyError reports a wait for the sync of an instance that ended before
// the sync did, so the caller gave up without touching the instance.
type SyncBusyError struct {
	Name  string
	Cause error
}

func (e *SyncBusyError) Error() string {
	return "the sync of " + strconv.Quote(e.Name) + " is still running: " + e.Cause.Error()
}

func (e *SyncBusyError) Unwrap() error { return e.Cause }

// MessageKey names the catalogue text of the error for the operator.
func (e *SyncBusyError) MessageKey() clitext.Key { return clitext.HostFaultConnectorSyncBusy }

// MessageParams gives no parameter: the catalogue text names no value.
func (e *SyncBusyError) MessageParams() map[string]any { return nil }

// SyncStopError reports a sync that was still running when the daemon stopped
// and that did not return within the bound the host gives it.
type SyncStopError struct {
	Instance string
}

func (e *SyncStopError) Error() string {
	return "sync of instance " + strconv.Quote(e.Instance) + " still running after the daemon stopped"
}

// SyncingInstances names the instances whose sync is running now, sorted.
func (s Service) SyncingInstances() []string {
	return s.gates.running()
}

type syncGates struct {
	mu      sync.Mutex
	slots   map[string]chan struct{}
	syncing map[string]bool
}

func (g *syncGates) running() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var names []string
	for name := range g.syncing {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (g *syncGates) beginSync(name string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.syncing[name] = true
}

func (g *syncGates) endSync(name string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.syncing, name)
}

func newSyncGates() *syncGates {
	return &syncGates{slots: make(map[string]chan struct{}), syncing: make(map[string]bool)}
}

func (g *syncGates) hold(ctx context.Context, name string) (func(), error) {
	slot := g.slot(name)
	if ctx.Err() == nil {
		select {
		case slot <- struct{}{}:
			return func() { <-slot }, nil
		case <-ctx.Done():
		}
	}
	return nil, refusal(slot, name, ctx.Err())
}

func refusal(slot chan struct{}, name string, cause error) error {
	if len(slot) == 0 {
		return cause
	}
	return &SyncBusyError{Name: name, Cause: cause}
}

func (g *syncGates) slot(name string) chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	slot, held := g.slots[name]
	if !held {
		slot = make(chan struct{}, 1)
		g.slots[name] = slot
	}
	return slot
}

// RunSyncs calls the connector's Sync on every instance of the catalogue, once
// at start and then every SyncEvery, until ctx ends. A failure is passed to
// warn and the next round goes on. It returns at once when the connector syncs
// nothing.
func (s Service) RunSyncs(ctx context.Context, warn func(instance string, err error)) {
	period := s.connector.SyncEvery()
	if period <= 0 {
		return
	}
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		s.syncRound(ctx, warn)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s Service) syncRound(ctx context.Context, warn func(string, error)) {
	instances, err := s.catalog.Load()
	if err != nil {
		if ctx.Err() == nil {
			warn("", err)
		}
		return
	}
	for _, instance := range instances {
		if ctx.Err() != nil {
			return
		}
		if err := s.syncInstance(ctx, instance.Name); err != nil && ctx.Err() == nil {
			warn(instance.Name, err)
		}
	}
}

func (s Service) syncInstance(ctx context.Context, name string) error {
	release, err := s.gates.hold(ctx, name)
	if err != nil {
		return err
	}
	defer release()
	s.gates.beginSync(name)
	defer s.gates.endSync(name)
	instance, err := s.catalog.Find(name)
	if _, missing := errors.AsType[*NotFoundError](err); missing {
		return nil
	}
	if err != nil {
		return err
	}
	config, secrets, err := s.inputsOf(instance)
	if err != nil {
		return err
	}
	return s.connector.Sync(ctx, config, secrets)
}
