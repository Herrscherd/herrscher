package host

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

const noticeRunFamily = "drive"

func runNoticeHost(t *testing.T, notices *noticeSlot, sessions []string, acknowledged chan []string) {
	t.Helper()
	fake := connectorstest.New(t, noticeRunFamily)
	fake.SetNotify(5*time.Millisecond, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		return []contracts.OperatorNotice{{ID: "notice-1", Key: "fake.notice.due"}}, nil
	})
	fake.SetAcknowledge(func(_ context.Context, _ contracts.ConnectorConfig, _ contracts.ConnectorSecrets, ids []string) error {
		acknowledged <- ids
		return nil
	})
	catalog := connectors.Open(filepath.Join(t.TempDir(), "drives"), noticeRunFamily)
	if err := catalog.Add(t.Context(), connectors.Instance{Name: "charlie", Kind: connectorstest.KindKeyed}, map[string]string{"secret": "topsecret"}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	verbs := &connectorVerbs{
		family:   noticeRunFamily,
		service:  connectors.NewService(catalog, fake.Connector()),
		messages: clitext.NewMessages(),
		lang:     func() i18n.Language { return i18n.English },
	}
	host := &connectorHost{families: map[string]*connectorVerbs{noticeRunFamily: verbs}}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		host.runNotifies(ctx, slog.New(slog.DiscardHandler), notices, func() []string { return sessions }, func() []Deps { return nil })
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
}

func TestAnAcknowledgedNoticeIsSentWhenThePostLanded(t *testing.T) {
	acknowledged := make(chan []string, 8)
	runNoticeHost(t, operatorReaching("alpha"), []string{"alpha"}, acknowledged)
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
	runNoticeHost(t, operatorReaching(), []string{"alpha"}, acknowledged)
	select {
	case ids := <-acknowledged:
		t.Fatalf("acknowledged %v although no session reached the operator", ids)
	case <-time.After(100 * time.Millisecond):
	}
}
