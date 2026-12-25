package connectors

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

type notifier = func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error)

func notifyService(t *testing.T, run notifier, instances ...Instance) Service {
	t.Helper()
	fake := connectorstest.New(t, testFamily)
	fake.SetNotify(syncPeriod, run)
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	for _, instance := range instances {
		if err := catalog.Add(t.Context(), instance, map[string]string{"secret": testSecret}, "secret"); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	return NewService(catalog, fake.Connector())
}

type notifyLoop struct {
	service Service
	deliver func(instance string, notice contracts.OperatorNotice) bool
	warn    func(instance string, err error)
}

func (l notifyLoop) start(t *testing.T) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		l.service.RunNotifies(ctx, l.deliver, l.warn)
	}()
	stop = func() {
		cancel()
		waitStopped(t, done)
	}
	t.Cleanup(stop)
	return stop
}

func offer[T any](values chan<- T, value T) {
	select {
	case values <- value:
	default:
	}
}

func TestNotifiesAreDeliveredWithTheirInstance(t *testing.T) {
	notice := contracts.OperatorNotice{ID: "dentist-1", Key: "fake.notice.due", Params: map[string]any{"Title": "dentist"}}
	service := notifyService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		return []contracts.OperatorNotice{notice}, nil
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	delivered := make(chan string, 8)
	notifyLoop{service: service, deliver: func(instance string, got contracts.OperatorNotice) bool {
		if got.Key != notice.Key {
			t.Errorf("key = %q, want %q", got.Key, notice.Key)
		}
		offer(delivered, instance)
		return true
	}}.start(t)
	if got := receive(t, delivered); got != "gdrive" {
		t.Fatalf("instance = %q, want gdrive", got)
	}
}

func TestNotifyFailureIsWarnedAndTheRoundGoesOn(t *testing.T) {
	failure := errors.New("the agenda is unreachable")
	service := notifyService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		return nil, failure
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	warned := make(chan error, 8)
	notifyLoop{
		service: service,
		deliver: func(string, contracts.OperatorNotice) bool { return true },
		warn:    func(_ string, err error) { offer(warned, err) },
	}.start(t)
	if got := receive(t, warned); !errors.Is(got, failure) {
		t.Fatalf("warned %v, want %v", got, failure)
	}
}

func TestNoNotifyLoopWhenTheConnectorNotifiesNothing(t *testing.T) {
	fake := connectorstest.New(t, testFamily)
	service := NewService(Open(filepath.Join(t.TempDir(), "drives"), testFamily), fake.Connector())
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.RunNotifies(t.Context(), func(string, contracts.OperatorNotice) bool {
			t.Error("a notice was delivered by a connector without Notify")
			return true
		}, nil)
	}()
	waitStopped(t, done)
}

func TestAnUndeliveredNoticeIsDeliveredOnceAfterARestart(t *testing.T) {
	notice := contracts.OperatorNotice{ID: "reminder-1", Key: "fake.notice.due", Params: map[string]any{"Title": "dentist"}}
	fake := connectorstest.New(t, testFamily)
	var acked atomic.Bool
	rounds := make(chan struct{}, 64)
	fake.SetNotify(syncPeriod, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		offer(rounds, struct{}{})
		if acked.Load() {
			return nil, nil
		}
		return []contracts.OperatorNotice{notice}, nil
	})
	acks := make(chan []string, 8)
	fake.SetAcknowledge(func(_ context.Context, _ contracts.ConnectorConfig, _ contracts.ConnectorSecrets, ids []string) error {
		acked.Store(true)
		acks <- ids
		return nil
	})
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	if err := catalog.Add(t.Context(), Instance{Name: "gdrive", Kind: connectorstest.KindKeyed}, map[string]string{"secret": testSecret}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}

	attempts := make(chan struct{}, 8)
	first := NewService(catalog, fake.Connector())
	stop := notifyLoop{service: first, deliver: func(string, contracts.OperatorNotice) bool {
		offer(attempts, struct{}{})
		return false
	}}.start(t)
	receive(t, attempts)
	receive(t, rounds)
	receive(t, rounds)
	select {
	case ids := <-acks:
		t.Fatalf("acknowledged %v after an undelivered notice, want nothing", ids)
	default:
	}
	stop()

	arrived := make(chan string, 8)
	restarted := NewService(catalog, fake.Connector())
	notifyLoop{service: restarted, deliver: func(_ string, got contracts.OperatorNotice) bool {
		offer(arrived, got.ID)
		return true
	}}.start(t)
	if got := receive(t, arrived); got != notice.ID {
		t.Fatalf("delivered %q, want %q", got, notice.ID)
	}
	if ids := receive(t, acks); len(ids) != 1 || ids[0] != notice.ID {
		t.Fatalf("acknowledged %v, want the delivered notice", ids)
	}
	select {
	case got := <-arrived:
		t.Fatalf("the notice %q arrived twice", got)
	case <-time.After(20 * syncPeriod):
	}
}

func TestAFailingInstanceDoesNotStopTheOthersNotices(t *testing.T) {
	failure := errors.New("the agenda is unreachable")
	service := notifyService(t, func(_ context.Context, config contracts.ConnectorConfig, _ contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		if config.Instance.String() == "broken" {
			return nil, failure
		}
		return []contracts.OperatorNotice{{ID: "notice-1", Key: "fake.notice.due"}}, nil
	}, Instance{Name: "broken", Kind: connectorstest.KindKeyed}, Instance{Name: "fine", Kind: connectorstest.KindKeyed})
	delivered := make(chan string, 8)
	warned := make(chan string, 8)
	notifyLoop{service: service, deliver: func(instance string, _ contracts.OperatorNotice) bool {
		offer(delivered, instance)
		return true
	}, warn: func(instance string, err error) {
		if !errors.Is(err, failure) {
			t.Errorf("warned %v, want %v", err, failure)
		}
		offer(warned, instance)
	}}.start(t)
	if got := receive(t, warned); got != "broken" {
		t.Fatalf("warned for %q, want the failing instance", got)
	}
	if got := receive(t, delivered); got != "fine" {
		t.Fatalf("delivered for %q, want the healthy instance", got)
	}
}

func TestAnAcknowledgementThatFailsIsRetriedWithoutPostingAgain(t *testing.T) {
	notice := contracts.OperatorNotice{ID: "reminder-1", Key: "fake.notice.due"}
	failure := errors.New("the agenda cannot write its state")
	fake := connectorstest.New(t, testFamily)
	rounds := make(chan int, 64)
	var calls atomic.Int32
	fake.SetNotify(syncPeriod, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		offer(rounds, int(calls.Add(1)))
		return []contracts.OperatorNotice{notice}, nil
	})
	fake.SetAcknowledge(func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets, []string) error {
		return failure
	})
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	if err := catalog.Add(t.Context(), Instance{Name: "gdrive", Kind: connectorstest.KindKeyed}, map[string]string{"secret": testSecret}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	var posts atomic.Int32
	warned := make(chan error, 64)
	notifyLoop{service: NewService(catalog, fake.Connector()), deliver: func(string, contracts.OperatorNotice) bool {
		posts.Add(1)
		return true
	}, warn: func(_ string, err error) { offer(warned, err) }}.start(t)
	for range 3 {
		receive(t, rounds)
	}
	if got := posts.Load(); got != 1 {
		t.Fatalf("notice posted %d times across three rounds with a failing acknowledgement, want once", got)
	}
	if err := receive(t, warned); !errors.Is(err, failure) {
		t.Fatalf("warned %v, want the acknowledgement failure", err)
	}
}

func TestANoticeWithoutIdentifierIsRefusedAndWarned(t *testing.T) {
	fake := connectorstest.New(t, testFamily)
	fake.SetNotify(syncPeriod, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		return []contracts.OperatorNotice{{Key: "fake.notice.due"}}, nil
	})
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	if err := catalog.Add(t.Context(), Instance{Name: "gdrive", Kind: connectorstest.KindKeyed}, map[string]string{"secret": testSecret}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	delivered := make(chan struct{}, 8)
	warned := make(chan error, 8)
	notifyLoop{service: NewService(catalog, fake.Connector()), deliver: func(string, contracts.OperatorNotice) bool {
		offer(delivered, struct{}{})
		return true
	}, warn: func(_ string, err error) { offer(warned, err) }}.start(t)
	if err := receive(t, warned); !errors.Is(err, ErrNoticeWithoutID) {
		t.Fatalf("warned %v, want ErrNoticeWithoutID", err)
	}
	select {
	case <-delivered:
		t.Fatal("a notice without identifier was delivered")
	case <-time.After(20 * syncPeriod):
	}
}

func TestAnAcknowledgedNoticeIsNotAcknowledgedAgain(t *testing.T) {
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	fake := connectorstest.New(t, testFamily)
	rounds := make(chan int, 64)
	var calls atomic.Int32
	var acked atomic.Bool
	fake.SetNotify(syncPeriod, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		offer(rounds, int(calls.Add(1)))
		if acked.Load() {
			return nil, nil
		}
		return []contracts.OperatorNotice{notice}, nil
	})
	acks := make(chan []string, 64)
	fake.SetAcknowledge(func(_ context.Context, _ contracts.ConnectorConfig, _ contracts.ConnectorSecrets, ids []string) error {
		acks <- ids
		acked.Store(true)
		return nil
	})
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	if err := catalog.Add(t.Context(), Instance{Name: "gdrive", Kind: connectorstest.KindKeyed}, map[string]string{"secret": testSecret}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	service := NewService(catalog, fake.Connector())
	stop := notifyLoop{
		service: service,
		deliver: func(string, contracts.OperatorNotice) bool { return true },
		warn:    func(_ string, err error) { t.Errorf("unexpected warning: %v", err) },
	}.start(t)
	for range 4 {
		receive(t, rounds)
	}
	stop()
	if got := len(acks); got != 1 {
		t.Fatalf("acknowledged %d times across four rounds, want once", got)
	}
	if ids := <-acks; len(ids) != 1 || ids[0] != "notice-1" {
		t.Fatalf("acknowledged %v, want [notice-1]", ids)
	}
	if pending := service.posted.pendingIDs("gdrive"); len(pending) != 0 {
		t.Fatalf("pending %v after the acknowledgement, want none", pending)
	}
}

func TestAForgottenInstanceKeepsNoPostedNotice(t *testing.T) {
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	fake := connectorstest.New(t, testFamily)
	rounds := make(chan int, 64)
	var calls atomic.Int32
	fake.SetNotify(syncPeriod, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		offer(rounds, int(calls.Add(1)))
		return []contracts.OperatorNotice{notice}, nil
	})
	fake.SetAcknowledge(func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets, []string) error {
		return errors.New("the connector refuses the acknowledgement")
	})
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	if err := catalog.Add(t.Context(), Instance{Name: "gdrive", Kind: connectorstest.KindKeyed}, map[string]string{"secret": testSecret}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	service := NewService(catalog, fake.Connector())
	stop := notifyLoop{
		service: service,
		deliver: func(string, contracts.OperatorNotice) bool { return true },
		warn:    func(string, error) {},
	}.start(t)
	receive(t, rounds)
	receive(t, rounds)
	stop()
	if pending := service.posted.pendingIDs("gdrive"); len(pending) != 1 {
		t.Fatalf("pending %v before the removal, want the unacknowledged notice", pending)
	}
	if _, err := service.Remove(t.Context(), "gdrive"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	restarted := newPostedNotices(catalog.Dir())
	if err := restarted.load(); err != nil {
		t.Fatalf("load after the removal: %v", err)
	}
	if pending := restarted.pendingIDs("gdrive"); len(pending) != 0 {
		t.Fatalf("pending %v after the instance was forgotten, want none", pending)
	}
}
