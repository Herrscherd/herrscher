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

func TestNotifiesAreDeliveredWithTheirInstance(t *testing.T) {
	notice := contracts.OperatorNotice{Key: "fake.notice.due", Params: map[string]any{"Title": "dentist"}}
	service := notifyService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		return []contracts.OperatorNotice{notice}, nil
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	delivered := make(chan string, 8)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go service.RunNotifies(ctx, func(instance string, got contracts.OperatorNotice) bool {
		if got.Key != notice.Key {
			t.Errorf("key = %q, want %q", got.Key, notice.Key)
		}
		delivered <- instance
		return true
	}, nil)
	if got := receive(t, delivered); got != "gdrive" {
		t.Fatalf("instance = %q, want gdrive", got)
	}
}

func TestNotifyFailureIsWarnedAndTheRoundGoesOn(t *testing.T) {
	failure := errors.New("the calendar is unreachable")
	service := notifyService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		return nil, failure
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	warned := make(chan error, 8)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go service.RunNotifies(ctx, func(string, contracts.OperatorNotice) bool { return true }, func(_ string, err error) {
		warned <- err
	})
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

func TestAnUndeliveredNoticeIsRetriedUntilDeliveredOnce(t *testing.T) {
	notice := contracts.OperatorNotice{Key: "fake.notice.due", Params: map[string]any{"Title": "dentist"}}
	var calls atomic.Int32
	service := notifyService(t, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		if calls.Add(1) == 1 {
			return []contracts.OperatorNotice{notice}, nil
		}
		return nil, nil
	}, Instance{Name: "gdrive", Kind: connectorstest.KindKeyed})
	var attempts atomic.Int32
	arrived := make(chan struct{}, 8)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go service.RunNotifies(ctx, func(string, contracts.OperatorNotice) bool {
		if attempts.Add(1) == 1 {
			return false
		}
		arrived <- struct{}{}
		return true
	}, nil)
	receive(t, arrived)
	select {
	case <-arrived:
		t.Fatal("the notice arrived twice")
	case <-time.After(20 * syncPeriod):
	}
}

func TestAFailingInstanceDoesNotStopTheOthersNotices(t *testing.T) {
	failure := errors.New("the calendar is unreachable")
	service := notifyService(t, func(_ context.Context, config contracts.ConnectorConfig, _ contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		if config.Instance.String() == "broken" {
			return nil, failure
		}
		return []contracts.OperatorNotice{{Key: "fake.notice.due"}}, nil
	}, Instance{Name: "broken", Kind: connectorstest.KindKeyed}, Instance{Name: "fine", Kind: connectorstest.KindKeyed})
	delivered := make(chan string, 8)
	warned := make(chan string, 8)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go service.RunNotifies(ctx, func(instance string, _ contracts.OperatorNotice) bool {
		delivered <- instance
		return true
	}, func(instance string, err error) {
		if !errors.Is(err, failure) {
			t.Errorf("warned %v, want %v", err, failure)
		}
		warned <- instance
	})
	if got := receive(t, warned); got != "broken" {
		t.Fatalf("warned for %q, want the failing instance", got)
	}
	if got := receive(t, delivered); got != "fine" {
		t.Fatalf("delivered for %q, want the healthy instance", got)
	}
}
