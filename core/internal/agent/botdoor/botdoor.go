// Package botdoor decides whether the bot of an agent answers a message that reached it on a gateway.
package botdoor

import (
	"context"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Rules keeps how an agent answers on each gateway, and the messages it accepted there.
type Rules interface {
	BotRule(agentName, gateway string) (bots.Rule, error)
	BotLedger(agentName, gateway string) (*bots.Ledger, error)
}

// Voices tells whether an agent has a bot of its own on a gateway.
type Voices interface {
	HasToken(gateway, agentName string) bool
}

// People tells who writes to a bot, and what a guest may reach.
type People interface {
	Identified(principal authz.Principal) authz.Principal
	Guest(principal authz.Principal) (bool, error)
	GuestMayReach(session string) bool
}

// Needs is what a door reads before it lets a message in.
type Needs struct {
	Rules      Rules
	Voices     Voices
	People     func() People
	FromChat   func(ctx context.Context) bool
	AgentOf    func(session string) string
	IsOperator func(identity string) bool
	SpentToday func(agentName, gateway string) (float64, error)
}

// Door holds back the messages the bot of an agent must not answer.
type Door struct {
	needs Needs
}

// New is the door that reads needs.
func New(needs Needs) *Door {
	return &Door{needs: needs}
}

// Admit counts a message for session and returns its reservation. The zero reservation goes with a message no bot rule concerns, and [contracts.ErrStaySilent] with one the bot leaves unanswered. A nil door lets everything in.
func (d *Door) Admit(ctx context.Context, session, gateway string) (bots.Reservation, error) {
	if d == nil || gateway == "" || !d.needs.FromChat(ctx) {
		return bots.Reservation{}, nil
	}
	agentName := d.needs.AgentOf(session)
	if agentName == "" || !d.needs.Voices.HasToken(gateway, agentName) {
		return bots.Reservation{}, nil
	}
	people := d.needs.People()
	principal := people.Identified(authz.PrincipalFrom(ctx))
	if principal.ID == "" {
		return bots.Reservation{}, nil
	}
	rule, err := d.needs.Rules.BotRule(agentName, gateway)
	if err != nil {
		slog.Warn("bot rule not read: the bot stays silent", "agent", agentName, "gateway", gateway, "err", err)
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	if !rule.Active {
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	guest, err := people.Guest(principal)
	if err != nil {
		return bots.Reservation{}, err
	}
	if guest && !people.GuestMayReach(session) {
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	if d.needs.IsOperator(principal.ID) {
		rule = rule.Unlimited()
	} else if d.capReached(agentName, gateway, rule) {
		return bots.Reservation{}, contracts.ErrStaySilent
	}
	ledger, err := d.needs.Rules.BotLedger(agentName, gateway)
	if err != nil {
		return bots.Reservation{}, err
	}
	return ledger.Reserve(rule, principal.ID)
}

func (d *Door) capReached(agentName, gateway string, rule bots.Rule) bool {
	if !rule.Capped() {
		return false
	}
	spent, err := d.needs.SpentToday(agentName, gateway)
	if err != nil {
		slog.Warn("bot daily cost not read: the message is let through", "agent", agentName, "gateway", gateway, "err", err)
		return false
	}
	return spent >= rule.Daily
}

// GiveBack uncounts a message whose delivery failed with cause, and returns cause.
func GiveBack(reservation bots.Reservation, cause error) error {
	if err := reservation.Release(); err != nil {
		slog.Warn("bot message count not given back", "err", err)
	}
	return cause
}
