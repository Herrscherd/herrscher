package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func (h *hub) admitBot(ctx context.Context, name string, inbound contracts.Inbound) error {
	gateway := inbound.Conversation.Gateway
	if h.agents == nil || gateway == "" || !isChatPrincipal(ctx) {
		return nil
	}
	session, found := h.st.FindSession(name)
	if !found || session.Agent == "" {
		return nil
	}
	principal := h.identified(authz.PrincipalFrom(ctx))
	if principal.ID == "" {
		return nil
	}
	rule, err := h.agents.BotRule(session.Agent, gateway)
	if err != nil {
		return err
	}
	if !rule.Active {
		return contracts.ErrStaySilent
	}
	guest, err := h.unlinkedGuest(principal)
	if err != nil {
		return err
	}
	if !guest {
		return nil
	}
	if !h.guestMayTalkTo(name) {
		return contracts.ErrStaySilent
	}
	ledger, err := h.agents.BotLedger(session.Agent, gateway)
	if err != nil {
		return err
	}
	return ledger.Admit(rule, principal.ID)
}
