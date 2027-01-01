// Package botdoor decides whether the bot of an agent answers a message that reached it on a gateway.
package botdoor

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Rules keeps how an agent answers on each gateway, and the messages it accepted there.
type Rules interface {
	BotRule(agentName, gatewayKind string) (bots.Rule, error)
	BotLedger(agentName, gatewayKind string) (*bots.Ledger, error)
}

// Voices tells whether an agent has a bot of its own on a gateway.
type Voices interface {
	HasToken(gatewayKind, agentName string) bool
}

// People tells who writes to a bot, and what a guest may reach.
type People interface {
	Identified(principal authz.Principal) authz.Principal
	Guest(principal authz.Principal) (bool, error)
	GuestMayReach(session string) bool
}

// Opening is what a new session would run on: the agent it would start with, and whether its backend can hold it to reading.
type Opening struct {
	Agent        string
	HoldsReading bool
}

// Needs is what a door reads before it lets a message in. ReadsOnly tells whether a session only reads, and Opens what a session asked for agentName would run on, the default agent when it is empty.
type Needs struct {
	Rules      Rules
	Voices     Voices
	People     func() People
	FromChat   func(ctx context.Context) bool
	AgentOf    func(session string) string
	IsOperator func(identity string) bool
	SpentToday func(agentName, gatewayKind string) (float64, error)
	ReadsOnly  func(session string) bool
	Opens      func(ctx context.Context, agentName string) (Opening, error)
	Visible    func(agentName string, principal authz.Principal) bool
}

// Door holds back the messages the bot of an agent must not answer.
type Door struct {
	needs Needs
}

// New is the door that reads needs.
func New(needs Needs) *Door {
	return &Door{needs: needs}
}

type judgment struct {
	agentName   string
	gatewayKind string
	rule        bots.Rule
	principal   authz.Principal
}

// Admit counts a message for session and returns its reservation. The zero reservation goes with a message no bot rule concerns, and [gateway.ErrStaySilent] with one the bot leaves unanswered. A nil door lets everything in.
func (d *Door) Admit(ctx context.Context, session, gatewayKind string) (bots.Reservation, error) {
	judged, concerned, err := d.judge(ctx, session, gatewayKind)
	if err != nil || !concerned {
		return bots.Reservation{}, err
	}
	ledger, err := d.needs.Rules.BotLedger(judged.agentName, judged.gatewayKind)
	if err != nil {
		return bots.Reservation{}, err
	}
	return ledger.Reserve(judged.rule, judged.principal.ID)
}

// Permits tells whether the bot would answer a message for session on gatewayKind, without counting it. A session a message reaches by another route passes the same door through it.
func (d *Door) Permits(ctx context.Context, session, gatewayKind string) error {
	_, _, err := d.judge(ctx, session, gatewayKind)
	return err
}

// Creation tells whether the session a chat asks for agentName must be held to reading, and gives [gateway.ErrStaySilent] when its bot opens none to the guest who asks. An empty agentName asks for the default agent.
func (d *Door) Creation(ctx context.Context, agentName string) (bool, error) {
	if d == nil || !d.needs.FromChat(ctx) {
		return false, nil
	}
	people := d.needs.People()
	principal := people.Identified(authz.PrincipalFrom(ctx))
	opening, openErr := d.needs.Opens(ctx, agentName)
	if _, refused := errors.AsType[*agent.VisibilityRefusedError](openErr); refused {
		return false, gateway.ErrStaySilent
	}
	if openErr == nil && !d.needs.Visible(opening.Agent, principal) {
		return false, gateway.ErrStaySilent
	}
	guest, err := people.Guest(principal)
	if err != nil || !guest {
		return false, err
	}
	gatewayKind, named := authz.GatewayOf(principal)
	if !named {
		return false, gateway.ErrStaySilent
	}
	if openErr != nil {
		slog.WarnContext(ctx, "runtime of a new session not known: the bot stays silent", "agent", agentName, "gateway", gatewayKind, "err", openErr)
		return false, gateway.ErrStaySilent
	}
	if opening.Agent == "" || !d.needs.Voices.HasToken(gatewayKind, opening.Agent) {
		return false, nil
	}
	rule, err := d.needs.Rules.BotRule(opening.Agent, gatewayKind)
	if err != nil {
		slog.WarnContext(ctx, "bot rule not read: the bot stays silent", "agent", opening.Agent, "gateway", gatewayKind, "err", err)
		return false, gateway.ErrStaySilent
	}
	if !rule.Active || !rule.Unknown.Reads() || !opening.HoldsReading {
		return false, gateway.ErrStaySilent
	}
	return true, nil
}

func (d *Door) judge(ctx context.Context, session, gatewayKind string) (judgment, bool, error) {
	if d == nil || gatewayKind == "" || !d.needs.FromChat(ctx) {
		return judgment{}, false, nil
	}
	agentName := d.needs.AgentOf(session)
	if agentName == "" {
		return judgment{}, false, nil
	}
	people := d.needs.People()
	principal := people.Identified(authz.PrincipalFrom(ctx))
	if principal.ID == "" {
		return judgment{}, false, nil
	}
	if !d.needs.Visible(agentName, principal) {
		return judgment{}, true, gateway.ErrStaySilent
	}
	if !d.needs.Voices.HasToken(gatewayKind, agentName) {
		return judgment{}, false, nil
	}
	rule, err := d.needs.Rules.BotRule(agentName, gatewayKind)
	if err != nil {
		slog.Warn("bot rule not read: the bot stays silent", "agent", agentName, "gateway", gatewayKind, "err", err)
		return judgment{}, true, gateway.ErrStaySilent
	}
	if !rule.Active {
		return judgment{}, true, gateway.ErrStaySilent
	}
	guest, err := people.Guest(principal)
	if err != nil {
		return judgment{}, true, err
	}
	if guest && !d.answersGuest(people, session, rule) {
		return judgment{}, true, gateway.ErrStaySilent
	}
	judged := judgment{agentName: agentName, gatewayKind: gatewayKind, rule: rule, principal: principal}
	if d.needs.IsOperator(principal.ID) {
		judged.rule = rule.Unlimited()
	} else if d.capReached(agentName, gatewayKind, rule) {
		return judgment{}, true, gateway.ErrStaySilent
	}
	return judged, true, nil
}

func (d *Door) answersGuest(people People, session string, rule bots.Rule) bool {
	return rule.Unknown.Reads() && people.GuestMayReach(session) && d.needs.ReadsOnly(session)
}

func (d *Door) capReached(agentName, gatewayKind string, rule bots.Rule) bool {
	if !rule.Capped() {
		return false
	}
	spent, err := d.needs.SpentToday(agentName, gatewayKind)
	if err != nil {
		slog.Warn("bot daily cost not read: the message is let through", "agent", agentName, "gateway", gatewayKind, "err", err)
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
