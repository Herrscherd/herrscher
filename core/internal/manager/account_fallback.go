package manager

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// SetNoticeRouter sends the host notices of new sessions to the gateway their home belongs to.
func (h *Handler) SetNoticeRouter(router noticeRouter) {
	h.notices = router
}

func (h *Handler) announceAccount(ctx context.Context, req createRequest, channelID string) {
	for _, notice := range req.notices {
		h.notifyChannel(ctx, req.name, req, channelID, notice)
	}
}

func (h *Handler) notifyChannel(ctx context.Context, session string, req createRequest, channelID string, notice contracts.Notice) {
	var gateways []string
	if req.talks.Adopted != "" {
		gateways = req.options.gateways
	}
	if h.notices != nil {
		h.notices.Notify(ctx, session, req.talks.Home, gateways, channelID, h.noticeLanguage(req.lang), notice)
	}
}
