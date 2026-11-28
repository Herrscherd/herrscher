package host

import (
	"log/slog"
	"os"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// BridgeCompactSettings returns the auto-compaction share and the context window of the session named session, as the daemon's state at statePath holds them, for a bridge to size its context resend. Zero for either means unknown.
func BridgeCompactSettings(owner *Messages, statePath, session string, cfg config.Config) (int, int) {
	if statePath == "" {
		return 0, 0
	}
	st, err := state.LoadState(statePath)
	if err != nil {
		slog.Warn("compaction settings unreadable, the context resend keeps the fallback floor", "err", err)
		return 0, 0
	}
	sess, ok := findSession(st, session)
	if !ok {
		return 0, 0
	}
	percent := defaultCompactPercent
	if cfg.CompactAt != nil {
		percent = *cfg.CompactAt
	}
	if sess.CompactPercent != nil {
		percent = *sess.CompactPercent
	}
	terms, err := resolvedTermsFor(BridgeModelDiscovery(owner, statePath))(sess)
	if err != nil {
		slog.Warn("session model unresolved, the context window comes from the vendor default", "err", err)
	}
	limits := contextwindow.NewLimits(os.Getenv(contextwindow.EnvVar()), cfg.ContextLimits)
	return percent, limits.LimitFor(sess.Vendor, terms.window)
}

func findSession(st *state.State, name string) (state.Session, bool) {
	for _, sess := range st.SnapshotSessions() {
		if sess.Name == name {
			return sess, true
		}
	}
	return state.Session{}, false
}
