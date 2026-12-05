package connectors

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// SyncAll runs the daemon sync of every instance of the catalogue, when the connector declares one.
func (s Service) SyncAll(ctx context.Context) error {
	if s.connector.SyncEvery() == 0 {
		return nil
	}
	instances, err := s.catalog.Load()
	if err != nil {
		return err
	}
	var failures []error
	for _, instance := range instances {
		if err := s.syncInstance(ctx, instance); err != nil {
			failures = append(failures, fmt.Errorf("sync of instance %s: %w", instance.Name, err))
		}
	}
	return errors.Join(failures...)
}

func (s Service) syncInstance(ctx context.Context, listed Instance) error {
	gate := s.gates.of(listed.Name)
	gate.turn.Lock()
	defer gate.turn.Unlock()
	instance, err := s.catalog.Find(listed.Name)
	var missing *NotFoundError
	if errors.As(err, &missing) {
		return nil
	}
	if err != nil {
		return err
	}
	config, err := instance.config(s.catalog.dir)
	if err != nil {
		return err
	}
	secrets, err := s.secretsOf(instance)
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	gate.arm(cancel)
	defer gate.disarm()
	err = s.connector.Sync(runCtx, config, secrets)
	if runCtx.Err() != nil && ctx.Err() == nil {
		return nil
	}
	return err
}

// SyncStopError reports an instance whose daemon sync was still running when the daemon stopped.
type SyncStopError struct {
	Instance string
}

func (e *SyncStopError) Error() string {
	return fmt.Sprintf("sync of instance %s still running after the daemon stopped", e.Instance)
}

// SyncingInstances names the instances whose daemon sync is running now.
func (s Service) SyncingInstances() []string {
	return s.gates.armed()
}

// RunSync syncs the catalogue at start and then at the connector's period until ctx ends, passing each failure to report, and returns at once when the connector declares no sync.
func (s Service) RunSync(ctx context.Context, report func(error)) {
	period := s.connector.SyncEvery()
	if period <= 0 {
		return
	}
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		if err := s.SyncAll(ctx); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
