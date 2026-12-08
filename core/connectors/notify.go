package connectors

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// RunNotifies calls the connector's Notify on every instance of the catalogue,
// once at start and then every NotifyEvery, until ctx ends. Each notice is
// passed to deliver with the instance it came from; the notices deliver reports
// posted are acknowledged to the connector, which returns the others again on
// the next round. A failure goes to warn. It returns at once when the connector
// notifies nothing.
func (s Service) RunNotifies(ctx context.Context, deliver func(instance string, notice contracts.OperatorNotice) bool, warn func(instance string, err error)) {
	period := s.connector.NotifyEvery()
	if period <= 0 {
		return
	}
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		s.notifyRound(ctx, deliver, warn)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s Service) notifyRound(ctx context.Context, deliver func(string, contracts.OperatorNotice) bool, warn func(string, error)) {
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
		if err := s.notifyInstance(ctx, instance.Name, deliver); err != nil && ctx.Err() == nil {
			warn(instance.Name, err)
		}
	}
}

func (s Service) notifyInstance(ctx context.Context, name string, deliver func(string, contracts.OperatorNotice) bool) error {
	release, err := s.gates.hold(ctx, name)
	if err != nil {
		return err
	}
	defer release()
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
	notices, err := s.connector.Notify(ctx, config, secrets)
	var posted []string
	for _, notice := range notices {
		if deliver(name, notice) && notice.ID != "" {
			posted = append(posted, notice.ID)
		}
	}
	if ackErr := s.connector.Acknowledge(ctx, config, secrets, posted); ackErr != nil && err == nil {
		err = ackErr
	}
	return err
}
