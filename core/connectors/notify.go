package connectors

import (
	"context"
	"errors"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ErrNoticeWithoutID is the refusal of a notice the connector returned with no identifier: the host cannot acknowledge it, so it would not be returned again.
var ErrNoticeWithoutID = errors.New("the connector returned a notice without identifier")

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
	notices, notifyErr := s.connector.Notify(ctx, config, secrets)
	var refused error
	for _, notice := range notices {
		if notice.ID == "" {
			refused = errors.Join(refused, ErrNoticeWithoutID)
			continue
		}
		if s.posted.has(name, notice.ID) {
			continue
		}
		if deliver(name, notice) {
			s.posted.add(name, notice.ID)
		}
	}
	return errors.Join(notifyErr, refused, s.acknowledge(ctx, config, secrets, name))
}

func (s Service) acknowledge(ctx context.Context, config contracts.ConnectorConfig, secrets contracts.ConnectorSecrets, name string) error {
	ids := s.posted.pendingIDs(name)
	if len(ids) == 0 {
		return nil
	}
	if err := s.connector.Acknowledge(ctx, config, secrets, ids); err != nil {
		return err
	}
	s.posted.acknowledged(name, ids)
	return nil
}

type postedNotices struct {
	mu      sync.Mutex
	pending map[string]map[string]bool
}

func newPostedNotices() *postedNotices {
	return &postedNotices{pending: make(map[string]map[string]bool)}
}

func (p *postedNotices) add(instance, noticeID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pending[instance] == nil {
		p.pending[instance] = make(map[string]bool)
	}
	p.pending[instance][noticeID] = true
}

func (p *postedNotices) has(instance, noticeID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pending[instance][noticeID]
}

func (p *postedNotices) pendingIDs(instance string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	ids := make([]string, 0, len(p.pending[instance]))
	for id := range p.pending[instance] {
		ids = append(ids, id)
	}
	return ids
}

func (p *postedNotices) acknowledged(instance string, ids []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, id := range ids {
		delete(p.pending[instance], id)
	}
}

func (p *postedNotices) forget(instance string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.pending, instance)
}
