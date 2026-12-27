package host

import (
	"context"
	"log/slog"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *hub) admitBot(ctx context.Context, name string, inbound contracts.Inbound) (bots.Reservation, error) {
	gateway := inbound.Conversation.Gateway
	if h.agents == nil || gateway == "" || !admission.FromChat(ctx) {
		return bots.Reservation{}, nil
	}
	session, found := h.st.FindSession(name)
	if !found || session.Agent == "" || !h.voices.HasToken(gateway, session.Agent) {
		return bots.Reservation{}, nil
	}
	principal := h.gate().Identified(authz.PrincipalFrom(ctx))
	if principal.ID == "" {
		return bots.Reservation{}, nil
	}
	rule, err := h.agents.BotRule(session.Agent, gateway)
	if err != nil {
		slog.Warn("bot rule not read: the bot stays silent", "agent", session.Agent, "gateway", gateway, "err", err)
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	if !rule.Active {
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	guest, err := h.gate().Guest(principal)
	if err != nil {
		return bots.Reservation{}, err
	}
	if guest && !h.gate().GuestMayReach(name) {
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	if h.isOperator(principal.ID) {
		rule = rule.Unlimited()
	} else if h.botDailyCapReached(session.Agent, gateway, rule) {
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	ledger, err := h.agents.BotLedger(session.Agent, gateway)
	if err != nil {
		return bots.Reservation{}, err
	}
	return ledger.Reserve(rule, principal.ID)
}

func (h *hub) isOperator(identity string) bool {
	person, linked := h.st.PersonOf(identity)
	return linked && person == authz.LocalPersonID
}

func (h *hub) botDailyCapReached(agentName, gateway string, rule bots.Rule) bool {
	if !rule.Capped() {
		return false
	}
	spent, err := botDailySpend(h.partDir, h.st, agentName, gateway)
	if err != nil {
		slog.Warn("bot daily cost not read: the message is let through", "agent", agentName, "gateway", gateway, "err", err)
		return false
	}
	return spent >= rule.Daily
}

func giveBackBot(reservation bots.Reservation, cause error) error {
	if err := reservation.Release(); err != nil {
		slog.Warn("bot message count not given back", "err", err)
	}
	return cause
}

func botOwnsSession(store *state.State, sessionName, agentName, gateway string) bool {
	session, found := store.FindSession(sessionName)
	return found && session.Agent == agentName && slices.Contains(session.Gateways, gateway)
}
