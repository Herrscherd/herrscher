package host

import (
	"context"
	"log/slog"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/deadline"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/session/voice"
	"github.com/Herrscherd/herrscher/core/internal/state/mcpview"
)

const signInCommandSeparator = " "

type signInNotice interface {
	post(ctx context.Context, session string, notice contracts.Notice, abandon operatorpost.Wait) func(context.Context) bool
	tell(ctx context.Context, session string, notice contracts.Notice, abandon operatorpost.Wait) func(context.Context)
}

type operatorSignInNotice struct {
	table  *sessionTable
	ledger *operatorpost.Ledger
}

func (n operatorSignInNotice) post(ctx context.Context, session string, notice contracts.Notice, abandon operatorpost.Wait) func(context.Context) bool {
	posted := make(chan func(context.Context) bool, 1)
	go func() {
		postCtx, cancel := context.WithTimeout(ctx, delivery.NoticeWait)
		defer cancel()
		withdraw, _, err := n.table.postToOperator(postCtx, session, notice, abandon, n.ledger)
		if err != nil {
			slog.Warn("the sign in notice for the operator was not posted", "err", err)
			withdraw = func(context.Context) bool { return true }
		}
		posted <- withdraw
	}()
	return func(withdrawCtx context.Context) bool {
		var withdrawn bool
		return deadline.Within(withdrawCtx, func() { withdrawn = (<-posted)(withdrawCtx) }) && withdrawn
	}
}

func (n operatorSignInNotice) tell(ctx context.Context, session string, notice contracts.Notice, abandon operatorpost.Wait) func(context.Context) {
	return n.table.tellGatewaysRecorded(ctx, session, notice, abandon, n.ledger)
}

type signInDesk struct {
	sessions mcpview.Sessions
	catalog  *mcpregistry.Catalog
	arrivals *signinwait.Arrivals
	holds    *signinwait.Holds
	notice   signInNotice
	limit    time.Duration
}

func (t *sessionTable) signIns() *signInDesk {
	if t.store == nil {
		return nil
	}
	return &signInDesk{
		sessions: mcpview.Sessions{Store: t.store},
		catalog:  mcpregistry.NewCatalog(t.store, t.keeper),
		arrivals: t.arrivals,
		holds:    t.holds,
		notice:   operatorSignInNotice{table: t, ledger: t.ledger},
		limit:    mcpregistry.SignInWait,
	}
}

func (s *signInDesk) gateOf(session string) func(*voice.Voice, *voice.Tongue) *signinwait.Gate {
	if s == nil {
		return nil
	}
	return func(speaking *voice.Voice, tongue *voice.Tongue) *signinwait.Gate {
		announcer := s.announcer(session, speaking, tongue)
		return signinwait.NewGate(signinwait.Needs{
			Pending: func(ctx context.Context) []string { return s.pendingHeld(ctx, session) },
			Arrival: func() <-chan struct{} { return s.arrival(session) },
			Ask: func(ctx context.Context, servers []string) func(context.Context) {
				return s.askHeld(ctx, session, announcer, servers)
			},
			GiveUp:       announcer.GiveUp,
			Limit:        s.limit,
			WithdrawWait: connectors.WithdrawWait,
		})
	}
}

func (s *signInDesk) pending(ctx context.Context, session string) []string {
	holder, found := s.sessions.Holder(session)
	if !found {
		return nil
	}
	return s.catalog.AwaitingSignIn(ctx, holder)
}

func (s *signInDesk) pendingHeld(ctx context.Context, session string) []string {
	pending := s.pending(ctx, session)
	s.holds.Refresh(session, pending)
	return pending
}

func (s *signInDesk) askHeld(ctx context.Context, session string, announcer signinwait.Announcer, servers []string) func(context.Context) {
	s.holds.Hold(session, servers)
	withdraw := announcer.Ask(ctx, servers)
	return func(withdrawCtx context.Context) {
		withdraw(withdrawCtx)
		s.holds.Release(session)
	}
}

func (s *signInDesk) arrival(session string) <-chan struct{} {
	person, _ := s.sessions.Person(session)
	return s.arrivals.Next(person)
}

func (s *signInDesk) announcer(session string, speaking *voice.Voice, tongue *voice.Tongue) signinwait.Announcer {
	return signinwait.Announcer{
		Show: speaking.ShowNotice,
		Open: func() signinwait.Request {
			return signInRequest{notice: s.notice, session: session, abandon: operatorpost.NewWait(tongue.Language(), contracts.CodeTurnInterrupted)}
		},
		Tell: func(ctx context.Context, notice contracts.Notice) {
			s.notice.tell(ctx, session, notice, operatorpost.Wait{})
		},
		Command: signInCommand,
	}
}

type signInRequest struct {
	notice  signInNotice
	session string
	abandon operatorpost.Wait
}

func (r signInRequest) Post(ctx context.Context, notice contracts.Notice) signinwait.Withdraw {
	withdraw := r.notice.post(ctx, r.session, notice, r.abandon)
	return func(withdrawCtx context.Context) { withdraw(withdrawCtx) }
}

func (r signInRequest) Tell(ctx context.Context, notice contracts.Notice) signinwait.Withdraw {
	return r.notice.tell(ctx, r.session, notice, r.abandon)
}

func signInCommand(server string) string {
	return strings.Join(mcpcmd.ConnectArgs(server), signInCommandSeparator)
}
