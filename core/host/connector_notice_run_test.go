package host

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

const noticeRunFamily = "drive"

type markerWriter struct {
	marker []byte
	once   sync.Once
	seen   chan struct{}
}

func newMarkerWriter(marker string) *markerWriter {
	return &markerWriter{marker: []byte(marker), seen: make(chan struct{})}
}

func (w *markerWriter) Write(p []byte) (int, error) {
	if bytes.Contains(p, w.marker) {
		w.once.Do(func() { close(w.seen) })
	}
	return len(p), nil
}

func runNoticeHost(t *testing.T, line operatorLine, acknowledged chan []string) (*markerWriter, func()) {
	t.Helper()
	heldBack := newMarkerWriter("connector notice held back")
	fake := connectorstest.New(t, noticeRunFamily)
	fake.SetNotify(5*time.Millisecond, func(context.Context, connector.Config, connector.Secrets) ([]connector.OperatorNotice, error) {
		return []connector.OperatorNotice{{ID: "notice-1", Key: "fake.notice.due"}}, nil
	})
	fake.SetAcknowledge(func(_ context.Context, _ connector.Config, _ connector.Secrets, ids []string) error {
		acknowledged <- ids
		return nil
	})
	catalog := connectors.Open(filepath.Join(t.TempDir(), "drives"), noticeRunFamily)
	if err := catalog.Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindKeyed}, map[string]string{"secret": "topsecret"}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	families := familiesOf(remindingOver(connectors.NewService(catalog, fake.Connector()), nil, line))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		families.RunNotifies(ctx, slog.New(slog.NewTextHandler(heldBack, nil)), func() []gateway.Gateway { return nil })
	}()
	halt := func() {
		stop()
		<-done
	}
	t.Cleanup(halt)
	return heldBack, halt
}

func TestAnAcknowledgedNoticeIsSentWhenThePostLanded(t *testing.T) {
	acknowledged := make(chan []string, 8)
	runNoticeHost(t, operatorReaching("alpha"), acknowledged)
	select {
	case ids := <-acknowledged:
		if len(ids) != 1 || ids[0] != "notice-1" {
			t.Fatalf("acknowledged %v, want [notice-1]", ids)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the posted notice was never acknowledged")
	}
}

func TestANoticeHeldBackIsNeverAcknowledged(t *testing.T) {
	acknowledged := make(chan []string, 8)
	heldBack, halt := runNoticeHost(t, operatorReaching(), acknowledged)
	select {
	case <-heldBack.seen:
	case <-time.After(5 * time.Second):
		t.Fatal("the notice was never considered for delivery")
	}
	halt()
	select {
	case ids := <-acknowledged:
		t.Fatalf("acknowledged %v although no session reached the operator", ids)
	default:
	}
}
