package manager

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *Handler) channelOpenedAt(sess state.Session, opened home.Opened) map[string]string {
	if !opened.Owned || len(sess.Gateways) == 0 {
		return nil
	}
	instant := h.clock().UTC().Format(time.RFC3339)
	instants := make(map[string]string, len(sess.Gateways))
	for _, gateway := range sess.Gateways {
		instants[gateway] = instant
	}
	return instants
}
