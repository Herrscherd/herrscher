package connectors

import (
	"context"
	"errors"
	"sync"
	"time"
)

type syncGates struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func newSyncGates() *syncGates {
	return &syncGates{locks: make(map[string]*sync.Mutex)}
}

func (g *syncGates) hold(name string) func() {
	g.mu.Lock()
	lock, held := g.locks[name]
	if !held {
		lock = &sync.Mutex{}
		g.locks[name] = lock
	}
	g.mu.Unlock()
	lock.Lock()
	return lock.Unlock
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
	release := s.gates.hold(name)
	defer release()
	instance, err := s.catalog.Find(name)
	if _, missing := errors.AsType[*NotFoundError](err); missing {
		return nil
	}
	if err != nil {
		return err
	}
	config, secrets, err := s.inputsOf(ctx, instance)
	if err != nil {
		return err
	}
	return s.connector.Sync(ctx, config, secrets)
}
