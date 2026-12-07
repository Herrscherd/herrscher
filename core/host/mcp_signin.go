package host

import (
	"context"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	mcpSignInWait         = 10 * time.Minute
	turnSignInRequiredKey = "turn.mcp_signin_required"
	turnSignInExpiredKey  = "turn.mcp_signin_expired"
	signInCommandParam    = "Command"
	signInCommand         = nsMCP + " " + verbMCPConnect
)

type signInWaits struct {
	mu      sync.Mutex
	changed chan struct{}
}

func newSignInWaits() *signInWaits {
	return &signInWaits{changed: make(chan struct{})}
}

func (w *signInWaits) watch() <-chan struct{} {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.changed
}

func (w *signInWaits) signalConnected() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	close(w.changed)
	w.changed = make(chan struct{})
}

func pendingSignIns(store *state.State, session string) []string {
	sess, found := store.FindSession(session)
	if !found {
		return nil
	}
	var pending []string
	for _, name := range store.ActiveMCPNames(sess.Agent, sess.Parent, session) {
		record, ok := store.FindMCPServer(name)
		if ok && record.Owner != "" && record.Owner == sess.Person && record.Cause == mcpregistry.CauseOAuthExpired {
			pending = append(pending, name)
		}
	}
	return pending
}

type signInNotice interface {
	post(ctx context.Context, session, text string) func(context.Context) bool
	tell(ctx context.Context, session, text string)
}

type operatorSignInNotice struct {
	table  *sessionTable
	ledger *operatorPostLedger
}

func (n operatorSignInNotice) post(ctx context.Context, session, text string) func(context.Context) bool {
	withdraw, _, err := n.table.postToOperator(ctx, session, text, n.ledger)
	if err != nil {
		slog.Warn("the sign in notice for the operator was not posted", "err", err)
		return func(context.Context) bool { return true }
	}
	return withdraw
}

func (n operatorSignInNotice) tell(ctx context.Context, session, text string) {
	n.table.tellGateways(ctx, session, text)
}

func (d *sessionDriver) awaitSignIns(ctx context.Context) bool {
	if d.signInStore == nil || d.notice == nil {
		return true
	}
	pending := pendingSignIns(d.signInStore, d.name)
	if len(pending) == 0 {
		return true
	}
	var withdrawals []func(context.Context) bool
	defer func() {
		for _, withdraw := range withdrawals {
			withdraw(ctx)
		}
	}()
	for _, name := range pending {
		text := d.hostText(turnSignInRequiredKey, map[string]any{nameParam: name, signInCommandParam: signInCommand + " " + name})
		withdrawals = append(withdrawals, d.notice.post(ctx, d.name, text))
		d.notice.tell(ctx, d.name, text)
	}
	timer := time.NewTimer(d.signInWait)
	defer timer.Stop()
	for {
		changed := d.signIns.watch()
		if len(pendingSignIns(d.signInStore, d.name)) == 0 {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			d.fanOut(ctx, contracts.Event{T: eventwire.EventStatus, Text: d.hostText(turnSignInExpiredKey, map[string]any{nameParam: pending[0]})})
			return false
		case <-changed:
		}
	}
}
