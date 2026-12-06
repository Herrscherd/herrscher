package host

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestAStopBoundsTheWaitForASyncThatIgnoresItsContext(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	fake.SetSync(time.Hour, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) error {
		close(started)
		<-release
		return nil
	})
	partDir := t.TempDir()
	catalog := connectors.Open(partDir, "drive")
	if err := catalog.Add(t.Context(), connectors.Instance{Name: "drive1", Kind: connectorstest.KindPlain}, nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	hosted := newConnectorHost(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, partDir, &noticeSlot{}, []*contracts.Connector{fake.Connector()})
	ctx, cancel := context.WithCancel(t.Context())
	syncStopped := make(chan struct{})
	go func() {
		defer close(syncStopped)
		hosted.runSyncs(ctx, slog.New(slog.DiscardHandler))
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the sync of drive1 never started: the catalogue at partDir should hold drive1, and RunSyncs should call its sync at once")
	}
	cancel()

	stuck := make(chan []error, 1)
	go func() { stuck <- awaitSyncStop(syncStopped, 200*time.Millisecond, hosted) }()
	select {
	case errs := <-stuck:
		var stopErr *connectors.SyncStopError
		if len(errs) != 1 || !errors.As(errs[0], &stopErr) || stopErr.Instance != "drive1" {
			t.Fatalf("stuck syncs = %v, want one SyncStopError naming drive1", errs)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stop waited past its bound for a sync that ignores its context")
	}
}
