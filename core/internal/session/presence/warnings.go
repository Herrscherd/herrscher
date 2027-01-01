package presence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

const lateShare = 3

// LateShare is the part of grace kept for what ends last, once the rest had its time.
func LateShare(grace time.Duration) time.Duration {
	return grace / lateShare
}

func (k *Keeper) newGrace() (inflight.Window, context.CancelFunc) {
	return inflight.NewWindow(k.needs.Grace-LateShare(k.needs.Grace), k.needs.Grace)
}

func (k *Keeper) journalStart(name string, err error) {
	if errors.Is(err, ErrClosed) {
		return
	}
	lang := k.needs.SessionLanguage(name)
	incarnation := k.incarnationOf(name)
	refusedIncarnation, known := k.refused[name]
	refused := known && refusedIncarnation == incarnation
	switch {
	case err == nil && refused:
		delete(k.refused, name)
		k.deferWarning(k.needs.Messages.For(lang).Text(clitext.WarnSessionStartRecovered, clitext.Params{clitext.ParamName: name}))
	case err != nil && !refused:
		k.refused[name] = incarnation
		k.deferWarning(k.needs.Messages.CausedText(lang, err, clitext.WarnSessionStart, clitext.Params{clitext.ParamName: name}))
	}
}

func (k *Keeper) forgetGoneRefusalsLocked() {
	for name, incarnation := range k.refused {
		if sess, recorded := k.needs.Sessions.Find(name); !recorded || sess.Incarnation != incarnation {
			delete(k.refused, name)
		}
	}
}

func (k *Keeper) deferWarning(text string) {
	k.deferred = append(k.deferred, k.needs.Sink.Enqueue([]byte(text+"\n")))
}

func (k *Keeper) releaseLifecycle() {
	pending := k.deferred
	k.deferred = nil
	k.lifecycle.Unlock()
	budget, stop := warnsink.Budget(k.needs.WarnBudget)
	defer stop()
	for _, await := range pending {
		obs.LogCleanup(await(budget))
	}
}

func (k *Keeper) flushWarningsWithin(window inflight.Window) {
	if !k.needs.Sink.Flush(window.Finished) {
		k.warnKeeperOverrun()
	}
}

func (k *Keeper) warnAcceptFailed(name string, cause error) {
	text := k.needs.Messages.CausedText(k.needs.SessionLanguage(name), cause, clitext.WarnSessionAcceptFailed, clitext.Params{clitext.ParamName: name})
	obs.LogWriteFailure(fmt.Fprintln(k.needs.Sink, text))
}

func (k *Keeper) warnSessionOverrun(name string) {
	params := clitext.Params{clitext.ParamName: name, clitext.ParamGrace: k.needs.Grace.String()}
	k.announce(k.needs.Messages.For(k.needs.SessionLanguage(name)).Text(clitext.WarnSessionTeardownOverrun, params))
}

func (k *Keeper) warnKeeperOverrun() {
	if k.overrunWarned.CompareAndSwap(false, true) {
		k.warnOverrun(clitext.WarnHubTeardownOverrun, k.needs.Grace)
	}
}

// WarnCommandOverrun tells the operator that a command outlived the budget its server gave it to stop.
func (k *Keeper) WarnCommandOverrun(budget time.Duration) {
	k.warnOverrun(clitext.WarnCommandHandlerOverrun, budget)
}

func (k *Keeper) warnPersistOverrun(grace time.Duration) {
	k.warnOverrun(clitext.WarnPersistOverrun, grace)
}

func (k *Keeper) warnOverrun(key clitext.Key, grace time.Duration) {
	k.announce(k.needs.Messages.For(k.needs.OperatorLanguage()).Text(key, clitext.Params{clitext.ParamGrace: grace.String()}))
}

func (k *Keeper) announce(text string) {
	obs.LogCleanup(k.needs.Sink.Announce(text))
}
