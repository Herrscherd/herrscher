package manager

import (
	"time"

	"github.com/Herrscherd/herrscher-contracts/protocol"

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

func followsOf(session state.Session) []protocol.SessionFollow {
	if len(session.Gateways) == 0 {
		return nil
	}
	follows := make([]protocol.SessionFollow, 0, len(session.Gateways))
	for _, gateway := range session.Gateways {
		follows = append(follows, protocol.SessionFollow{
			Gateway:         gateway,
			Place:           session.PinnedChannel(gateway),
			Level:           session.NotifyLevels[gateway],
			ThreadCreatedAt: session.GatewayOpenedAt[gateway],
		})
	}
	return follows
}
