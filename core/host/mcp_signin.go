package host

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	mcpSignInWait          = 10 * time.Minute
	signInCommand          = nsMCP + " " + verbMCPConnect
	signInNamesSeparator   = ", "
	signInCommandSeparator = " "
)

type signInOutcome uint8

const (
	signInReady signInOutcome = iota
	signInInterrupted
	signInExpired
	signInStopped
)

type signInWaits struct {
	mu      sync.Mutex
	changed map[string]chan struct{}
}

func newSignInWaits() *signInWaits {
	return &signInWaits{changed: make(map[string]chan struct{})}
}

func (w *signInWaits) watch(owner string) <-chan struct{} {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.changed[owner] == nil {
		w.changed[owner] = make(chan struct{})
	}
	return w.changed[owner]
}

func (w *signInWaits) signalConnected(owner string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if waiting := w.changed[owner]; waiting != nil {
		close(waiting)
		delete(w.changed, owner)
	}
}

func effectiveOwner(record mcp.Record) string {
	if record.Owner == "" {
		return state.LocalPersonID
	}
	return record.Owner
}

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
		if ok && effectiveOwner(record) == sess.Person && (mcpregistry.AwaitsSignIn(record) || keeper.LacksTokens(ctx, record)) {
			pending = append(pending, name)
		}
	}
	return pending
}

type signInNotice interface {
	post(ctx context.Context, session string, notice contracts.Notice, abandon abandonedWait) func(context.Context) bool
	tell(ctx context.Context, session string, notice contracts.Notice, abandon abandonedWait) func(context.Context)
}

func runWithin(ctx context.Context, run func()) bool {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		run()
	}()
	select {
	case <-finished:
		return true
	case <-ctx.Done():
		return false
	}
}

type operatorSignInNotice struct {
	table  *sessionTable
	ledger *operatorPostLedger
}

func (n operatorSignInNotice) post(ctx context.Context, session string, notice contracts.Notice, abandon abandonedWait) func(context.Context) bool {
	posted := make(chan func(context.Context) bool, 1)
	go func() {
		postCtx, cancel := context.WithTimeout(ctx, noticeTimeout)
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
		return runWithin(withdrawCtx, func() { withdrawn = (<-posted)(withdrawCtx) }) && withdrawn
	}
}

func (n operatorSignInNotice) tell(ctx context.Context, session string, notice contracts.Notice, abandon abandonedWait) func(context.Context) {
	return n.table.tellGatewaysRecorded(ctx, session, notice, abandon, n.ledger)
}

func (d *sessionDriver) suspend() <-chan struct{} {
	d.suspendMu.Lock()
	defer d.suspendMu.Unlock()
	d.suspended = make(chan struct{})
	return d.suspended
}

func (d *sessionDriver) resume() {
	d.suspendMu.Lock()
	defer d.suspendMu.Unlock()
	d.suspended = nil
}

func (d *sessionDriver) cancelSuspension() {
	d.suspendMu.Lock()
	defer d.suspendMu.Unlock()
	if d.suspended != nil {
		close(d.suspended)
		d.suspended = nil
	}
}

func (d *sessionDriver) awaitSignIns(ctx context.Context) signInOutcome {
	if d.signInStore == nil || d.notice == nil {
		return signInReady
	}
	interrupted := d.suspend()
	defer d.resume()
	pending := pendingSignIns(ctx, d.signInStore, d.signInKeeper, d.name)
	if len(pending) == 0 {
		return signInReady
	}
	owner := sessionPerson(d.signInStore, d.name)
	var withdrawals []func(context.Context) bool
	defer func() {
		withdrawCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), operatorWithdrawWait)
		defer cancel()
		for _, withdraw := range withdrawals {
			withdraw(withdrawCtx)
		}
	}()
	wait := d.abandonedSignIn()
	for _, name := range pending {
		withdrawals = append(withdrawals, d.announceSignIn(ctx, signInRequiredNotice(name), wait))
	}
	timer := time.NewTimer(d.signInWait)
	defer timer.Stop()
	for {
		changed := d.signIns.watch(owner)
		if len(pendingSignIns(ctx, d.signInStore, d.signInKeeper, d.name)) == 0 {
			return signInReady
		}
		select {
		case <-ctx.Done():
			return signInStopped
		case <-interrupted:
			return signInInterrupted
		case <-timer.C:
			return d.expireSignIns(ctx)
		case <-changed:
		}
	}
}

func (d *sessionDriver) expireSignIns(ctx context.Context) signInOutcome {
	remaining := pendingSignIns(ctx, d.signInStore, d.signInKeeper, d.name)
	if len(remaining) == 0 {
		return signInReady
	}
	notice := signInExpiredNotice(remaining)
	d.fanOutNotice(ctx, notice)
	d.notice.tell(ctx, d.name, notice, abandonedWait{})
	return signInExpired
}

func (d *sessionDriver) announceSignIn(ctx context.Context, notice contracts.Notice, abandon abandonedWait) func(context.Context) bool {
	d.fanOutNotice(ctx, notice)
	withdraw := d.notice.post(ctx, d.name, notice, abandon)
	forget := d.notice.tell(ctx, d.name, notice, abandon)
	return func(withdrawCtx context.Context) bool {
		forget(withdrawCtx)
		return withdraw(withdrawCtx)
	}
}

func (d *sessionDriver) abandonedSignIn() abandonedWait {
	return abandonedWait{ID: newRecordToken(), Lang: d.textLanguage()(), Code: contracts.CodeTurnInterrupted}
}

func signInRequiredNotice(name string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeMCPSignInRequired, Args: []contracts.Arg{
		contracts.Text(clitext.ParamName, name),
		contracts.Text(clitext.ParamCommand, signInCommandLine(name)),
	}}
}

func signInCommandLine(name string) string {
	return signInCommand + signInCommandSeparator + name
}

func signInExpiredNotice(names []string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeMCPSignInExpired, Args: []contracts.Arg{
		contracts.Text(clitext.ParamNames, strings.Join(names, signInNamesSeparator)),
	}}
}
