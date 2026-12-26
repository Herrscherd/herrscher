package host

import (
	"context"
	"log/slog"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/deadline"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/session/voice"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	signInNamesSeparator   = ", "
	signInCommandSeparator = " "
)

func sessionPerson(store *state.State, session string) string {
	sess, found := store.FindSession(session)
	if !found {
		return ""
	}
	return sess.Person
}

func pendingSignIns(ctx context.Context, store *state.State, keeper *mcpregistry.Keeper, session string) []string {
	sess, found := store.FindSession(session)
	if !found {
		return nil
	}
	var pending []string
	for _, name := range store.ActiveMCPNames(sess.Agent, sess.Parent, session) {
		record, ok := store.FindMCPServer(name)
		if ok && mcpregistry.SignInOwner(record, authz.LocalPersonID) == sess.Person && (mcpregistry.AwaitsSignIn(record) || keeper.LacksTokens(ctx, record)) {
			pending = append(pending, name)
		}
	}
	return pending
}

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
	store    *state.State
	keeper   *mcpregistry.Keeper
	arrivals *signinwait.Arrivals
	notice   signInNotice
	limit    time.Duration
}

func (t *sessionTable) signIns() *signInDesk {
	if t.store == nil {
		return nil
	}
	return &signInDesk{
		store:    t.store,
		keeper:   t.keeper,
		arrivals: t.arrivals,
		notice:   operatorSignInNotice{table: t, ledger: t.ledger},
		limit:    mcpregistry.SignInWait,
	}
}

func (s *signInDesk) gateOf(session string) func(*voice.Voice, *voice.Tongue) *signinwait.Gate {
	if s == nil {
		return nil
	}
	return func(speaking *voice.Voice, tongue *voice.Tongue) *signinwait.Gate {
		return signInWatch{signInDesk: s, session: session, voice: speaking, tongue: tongue}.gate()
	}
}

type signInWatch struct {
	*signInDesk

	session string
	voice   *voice.Voice
	tongue  *voice.Tongue
}

func (w signInWatch) gate() *signinwait.Gate {
	return signinwait.NewGate(signinwait.Needs{
		Pending: func(ctx context.Context) []string {
			return pendingSignIns(ctx, w.store, w.keeper, w.session)
		},
		Arrival:      func() <-chan struct{} { return w.arrivals.Next(sessionPerson(w.store, w.session)) },
		Ask:          w.ask,
		GiveUp:       w.giveUp,
		Limit:        w.limit,
		WithdrawWait: connectors.WithdrawWait,
	})
}

func (w signInWatch) ask(ctx context.Context, servers []string) func(context.Context) {
	abandon := operatorpost.NewWait(w.tongue.Language(), contracts.CodeTurnInterrupted)
	withdrawals := make([]func(context.Context), 0, len(servers))
	for _, server := range servers {
		withdrawals = append(withdrawals, w.announce(ctx, signInRequiredNotice(server), abandon))
	}
	return func(withdrawCtx context.Context) {
		for _, withdraw := range withdrawals {
			withdraw(withdrawCtx)
		}
	}
}

func (w signInWatch) announce(ctx context.Context, notice contracts.Notice, abandon operatorpost.Wait) func(context.Context) {
	w.voice.ShowNotice(ctx, notice)
	withdraw := w.notice.post(ctx, w.session, notice, abandon)
	forget := w.notice.tell(ctx, w.session, notice, abandon)
	return func(withdrawCtx context.Context) {
		forget(withdrawCtx)
		withdraw(withdrawCtx)
	}
}

func (w signInWatch) giveUp(ctx context.Context, servers []string) {
	notice := signInExpiredNotice(servers)
	w.voice.ShowNotice(ctx, notice)
	w.notice.tell(ctx, w.session, notice, operatorpost.Wait{})
}

func signInRequiredNotice(name string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeMCPSignInRequired, Args: []contracts.Arg{
		contracts.Text(clitext.ParamName, name),
		contracts.Text(clitext.ParamCommand, strings.Join(mcpcmd.ConnectArgs(name), signInCommandSeparator)),
	}}
}

func signInExpiredNotice(names []string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeMCPSignInExpired, Args: []contracts.Arg{
		contracts.Text(clitext.ParamNames, strings.Join(names, signInNamesSeparator)),
	}}
}
