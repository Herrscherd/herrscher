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

func (s Service) syncInstance(ctx context.Context, instance Instance) error {
	config, err := instance.config(s.catalog.dir)
	if err != nil {
		return err
	}
	secrets := instanceSecrets{catalog: s.catalog, name: instance.Name, sole: soleSecret(s.kindOf(instance.Kind))}
	return s.connector.Sync(ctx, config, secrets)
}

// RunSync syncs the catalogue once at start and then at the connector's period, until ctx ends,
// passing each failure to report. It returns at once when the connector declares no sync.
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
