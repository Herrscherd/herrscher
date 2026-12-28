package host

import (
	"context"
	"log/slog"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
)

type botDoor struct {
	door    *frontDoor
	store   *state.State
	agents  *agent.Store
	voices  *agent.Directory
	partDir string
}

func (d *botDoor) admitBot(ctx context.Context, name string, inbound contracts.Inbound) (bots.Reservation, error) {
	gateway := inbound.Conversation.Gateway
	if d.agents == nil || gateway == "" || !admission.FromChat(ctx) {
		return bots.Reservation{}, nil
	}
	session, found := d.store.FindSession(name)
	if !found || session.Agent == "" || !d.voices.HasToken(gateway, session.Agent) {
		return bots.Reservation{}, nil
	}
	principal := d.door.gate().Identified(authz.PrincipalFrom(ctx))
	if principal.ID == "" {
		return bots.Reservation{}, nil
	}
	rule, err := d.agents.BotRule(session.Agent, gateway)
	if err != nil {
		slog.Warn("bot rule not read: the bot stays silent", "agent", session.Agent, "gateway", gateway, "err", err)
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	if !rule.Active {
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	guest, err := d.door.gate().Guest(principal)
	if err != nil {
		return bots.Reservation{}, err
	}
	if guest && !d.door.gate().GuestMayReach(name) {
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	if d.isOperator(principal.ID) {
		rule = rule.Unlimited()
	} else if d.botDailyCapReached(session.Agent, gateway, rule) {
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	ledger, err := d.agents.BotLedger(session.Agent, gateway)
	if err != nil {
		return bots.Reservation{}, err
	}
	return ledger.Reserve(rule, principal.ID)
}

func (d *botDoor) isOperator(identity string) bool {
	person, linked := d.store.PersonOf(identity)
	return linked && person == authz.LocalPersonID
}

func (d *botDoor) botDailyCapReached(agentName, gateway string, rule bots.Rule) bool {
	if !rule.Capped() {
		return false
	}
	spent, err := usagefeed.SpentToday(d.partDir, func(session string) bool {
		return botOwnsSession(d.store, session, agentName, gateway)
	})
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

func botPending(store *state.State, approvals *approvaldesk.Desk, agentName, gateway string) int {
	if approvals == nil {
		return 0
	}
	pending := 0
	waiting := approvals.Waiting()
	for index := range waiting {
		if botOwnsSession(store, waiting[index].Session, agentName, gateway) {
			pending++
		}
	}
	return pending
}
