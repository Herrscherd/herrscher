package manager

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *Handler) channelOpenedAt(sess state.Session, slot channelSlot) map[string]string {
	if !slot.owned || len(sess.Gateways) == 0 {
		return nil
	}
	instant := h.clock().UTC().Format(time.RFC3339)
	opened := make(map[string]string, len(sess.Gateways))
	for _, gateway := range sess.Gateways {
		opened[gateway] = instant
	}
	return opened
}
