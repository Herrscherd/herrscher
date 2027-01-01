package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/health"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const healthWindow = 90 * time.Second

func serveHealth(ctx context.Context, addr string, monitor *health.Health, messages *clitext.Messages, lang languageSource, warn io.Writer) {
	srv := newHealthServer(addr, monitor)
	go func() { <-ctx.Done(); obs.CloseRead(srv) }()
	if err := srv.ListenAndServe(); err != nil && ctx.Err() == nil {
		warnLiveCaused(messages, warn, lang, err, clitext.WarnHealthServer, nil)
	}
}

func newHealthServer(addr string, monitor *health.Health) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(writer http.ResponseWriter, _ *http.Request) {
		snap := monitor.Snapshot(time.Now(), healthWindow)
		writer.Header().Set("Content-Type", "application/json")
		if !snap.Online {
			writer.WriteHeader(http.StatusServiceUnavailable)
		}
		obs.LogCleanup(json.NewEncoder(writer).Encode(snap))
	})
	return &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: healthReadHeaderTimeout}
}

func pingLoop(ctx context.Context, prober gateway.Prober, monitor *health.Health) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ms, err := prober.Probe(ctx); err == nil {
				monitor.Ping(time.Now(), ms)
			}
		}
	}
}

func statusContent(instanceID string, snap health.Snapshot) string {
	dot, word := "🟢", "online"
	if !snap.Online {
		dot, word = "🔴", "offline"
	}
	uptime := (time.Duration(snap.UptimeS) * time.Second).String()
	prefix := "[" + instanceID + "] "
	metrics := snap.Metrics
	return fmt.Sprintf("%s%s **herrscher %s** · uptime %s · ping %dms · %d sessions · turns %d done/%d abandoned · %d restarts",
		prefix, dot, word, uptime, snap.PingMS, snap.Sessions, metrics.TurnsCompleted, metrics.TurnsAbandoned, metrics.BridgeRestarts)
}

func statusLoop(ctx context.Context, channels gateway.ChannelReader, channelID string, hostState *state.State, monitor *health.Health, instanceID string, enabled func() bool) {
	ticker := time.NewTicker(statusInterval)
	defer ticker.Stop()
	render := func() {
		if !enabled() {
			return
		}
		snap := monitor.Snapshot(time.Now(), healthWindow)
		content := statusContent(instanceID, snap)
		messageID, err := channels.UpsertStatusMessage(ctx, channelID, hostState.StatusMessageID, content)
		if err == nil && messageID != hostState.StatusMessageID {
			obs.LogCleanup(hostState.SetStatusMessageID(messageID))
		}
	}
	render()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			render()
		}
	}
}
