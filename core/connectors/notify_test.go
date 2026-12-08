package connectors

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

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
	go service.RunNotifies(ctx, func(instance string, got contracts.OperatorNotice) {
		if got.Key != notice.Key {
			t.Errorf("key = %q, want %q", got.Key, notice.Key)
		}
		delivered <- instance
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
	go service.RunNotifies(ctx, func(string, contracts.OperatorNotice) {}, func(_ string, err error) {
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
		service.RunNotifies(t.Context(), func(string, contracts.OperatorNotice) {
			t.Error("a notice was delivered by a connector without Notify")
		}, nil)
	}()
	waitStopped(t, done)
}
