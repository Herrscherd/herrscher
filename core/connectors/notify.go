package connectors

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ErrNoticeWithoutID is the refusal of a notice the connector returned with no identifier: the host cannot acknowledge it, so it would not be returned again.
var ErrNoticeWithoutID = errors.New("the connector returned a notice without identifier")

// RunNotifies delivers the notices of every instance each NotifyEvery until ctx ends, acknowledging those deliver reports posted.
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
	if err := s.posted.load(); err != nil {
		return err
	}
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
	notices, notifyErr := s.connector.Notify(ctx, config, secrets)
	var faults error
	for _, notice := range notices {
		if notice.ID == "" {
			faults = errors.Join(faults, ErrNoticeWithoutID)
			continue
		}
		if s.posted.has(name, notice) {
			continue
		}
		s.posted.settle(name, []string{notice.ID})
		if deliver(name, notice) {
			s.posted.add(name, notice)
			faults = errors.Join(faults, s.posted.save())
		}
	}
	return errors.Join(notifyErr, faults, s.acknowledge(ctx, config, secrets, name), s.posted.save())
}

func (s Service) acknowledge(ctx context.Context, config contracts.ConnectorConfig, secrets contracts.ConnectorSecrets, name string) error {
	ids := s.posted.pendingIDs(name)
	if len(ids) == 0 {
		return nil
	}
	if err := s.connector.Acknowledge(ctx, config, secrets, ids); err != nil {
		return err
	}
	s.posted.settle(name, ids)
	return nil
}
