package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/health"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type statusRecorder struct {
	gateway.ChannelReader
	upserts int
}

func (r *statusRecorder) UpsertStatusMessage(context.Context, string, string, string) (string, error) {
	r.upserts++
	return "status-1", nil
}

func TestTheStatusMessageIsNotUpdatedWhileItsGatewayIsCutAndResumesAtSwitchOn(t *testing.T) {
	store := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		return os.WriteFile(name, data, perm)
	})
	reader := &statusRecorder{}
	enabled := func() bool { return store.GatewayEnabled("chat") }
	monitor := health.NewHealth(time.Now())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := store.ChangeGatewayEnabled("chat", false); err != nil {
		t.Fatal(err)
	}
	statusLoop(ctx, reader, "channel", store, monitor, "instance", enabled)
	if reader.upserts != 0 {
		t.Fatalf("status updates while cut = %d, want none", reader.upserts)
	}

	if err := store.ChangeGatewayEnabled("chat", true); err != nil {
		t.Fatal(err)
	}
	statusLoop(ctx, reader, "channel", store, monitor, "instance", enabled)
	if reader.upserts != 1 {
		t.Fatalf("status updates after switching on = %d, want 1", reader.upserts)
	}
}
