package host

import (
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/homenotice"
)

func newHomeNotices(sessions *sessionTable) *homenotice.Teller {
	return homenotice.New(homenotice.Needs{
		Gateways: sessions.gateways,
		Announce: sessions.notices.Announce,
		Holds:    func(notice contracts.Notice) bool { return sessions.quiet.Holds(notice, false) },
		Enabled:  sessions.store.GatewayEnabled,
		Routes:   sessions.noticeRoutes,
		Log:      slog.Default(),
	})
}
