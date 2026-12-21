package host

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	selfRestartWindow = 10 * time.Minute
	verbEnvSet        = "env set"
	verbEnvUnset      = "env unset"
	verbSetBudget     = "session set-budget"
)

type selfRestarts struct {
	mu    sync.Mutex
	store *state.State
	now   func() time.Time
}

func newSelfRestarts(store *state.State) *selfRestarts {
	return &selfRestarts{store: store, now: time.Now}
}

func restartsTheDaemon(index cli.CommandIndex, path []string) bool {
	facts, mounted := index.Mounted(path)
	return mounted && facts.Restarts
}

func (r *selfRestarts) admit(session string) error {
	if r == nil || r.store == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	if previous, ok := r.store.LastSelfRestart(session); ok && now.Sub(previous) < selfRestartWindow {
		return &accessDeniedError{Reason: fmt.Sprintf(
			"herrscher: session %q already restarted the daemon %s ago; a session restarts it once every %s.",
			session, now.Sub(previous).Round(time.Second), selfRestartWindow,
		)}
	}
	return r.store.RecordSelfRestart(session, now, now.Add(-selfRestartWindow))
}

func (h *hub) guardSessionCall(ctx context.Context, session string, path []string, input contracts.Input, args []string) error {
	if verbs, ok := h.connectors.of(path); ok {
		return verbs.guard(ctx, session, path, input, args)
	}
	switch strings.Join(path, " ") {
	case verbEnvSet, verbEnvUnset:
		if vault.IsSecretEnv(input.Get(paramKey)) {
			return &accessDeniedError{Reason: errSecretSession.Error()}
		}
	case verbSetBudget:
		return budgetWithinParent(h.st, session, input)
	}
	return nil
}

type budgetCap struct {
	param  string
	parent func(state.Session) float64
}

func budgetCaps() []budgetCap {
	return []budgetCap{
		{"cost-cap", func(s state.Session) float64 { return s.CostCap }},
		{"token-cap", func(s state.Session) float64 { return float64(s.TokenCap) }},
		{"cohort-cost-cap", func(s state.Session) float64 { return s.CohortCostCap }},
		{"cohort-token-cap", func(s state.Session) float64 { return float64(s.CohortTokenCap) }},
	}
}

func budgetWithinParent(store *state.State, caller string, input contracts.Input) error {
	if store == nil {
		return nil
	}
	target, ok := store.FindSession(input.Get(paramName))
	if !ok || target.Parent == "" {
		return nil
	}
	parent, ok := store.FindSession(target.Parent)
	if !ok {
		return nil
	}
	for _, budget := range budgetCaps() {
		raw, set := input.Lookup(budget.param)
		ceiling := budget.parent(parent)
		if !set || raw == "" || ceiling <= 0 {
			continue
		}
		asked, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			continue
		}
		if asked <= 0 || asked > ceiling {
			return &accessDeniedError{Reason: fmt.Sprintf(
				"herrscher: session %q may not set %s of %q to %s: its parent %q is capped at %s, and a session never goes above its parent.",
				caller, budget.param, target.Name, raw, parent.Name, strconv.FormatFloat(ceiling, 'f', -1, 64),
			)}
		}
	}
	return nil
}

const announcedSubjectRunes = 240

func clippedSubject(subject string) string {
	runes := []rune(subject)
	if len(runes) <= announcedSubjectRunes {
		return subject
	}
	return string(runes[:announcedSubjectRunes]) + "…"
}

func (h *hub) operatorChannel() operatorChannel {
	return operatorChannel{
		reaches: func(session string) bool { return h.sessions != nil && h.sessions.reachesOperator(session) },
		post: func(ctx context.Context, session string, notice contracts.Notice, ledger *operatorPostLedger) (func(context.Context) bool, bool, error) {
			if h.sessions == nil {
				return func(context.Context) bool { return true }, false, nil
			}
			return h.sessions.postToOperator(ctx, session, notice, abandonedWait{}, ledger)
		},
		language: func(session string) i18n.Language { return h.sessionLanguageSource(session)() },
		tell: func(ctx context.Context, session string, notice contracts.Notice) {
			if h.sessions != nil {
				h.sessions.tellGateways(ctx, session, notice)
			}
		},
	}
}

func (h *hub) announce(session string, notice contracts.Notice) {
	if h.eventPublisher == nil || session == "" {
		return
	}
	h.eventPublisher(session, contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}

const (
	resumeWait  = 2 * time.Minute
	resumeRetry = 2 * time.Second
)

func resumeAfterSelfRestart(ctx context.Context, store *state.State, seed func(session, task string) bool, text func(session string) string, postpone func(session string), log *slog.Logger) {
	pending, err := store.TakeRestartResumes()
	if err != nil {
		log.Warn("self restart: the sessions to resume were not read, they remain pending until the next start", "err", err)
	}
	deadline := time.Now().Add(resumeWait)
	defer func() {
		if len(pending) == 0 {
			return
		}
		if keepErr := store.KeepRestartResumes(pending); keepErr != nil {
			log.Error("self restart: the sessions not resumed could not be kept for the next start", "err", keepErr, "sessions", pending)
			return
		}
		for _, session := range pending {
			log.Warn("self restart: the session was not resumed in this run, it stays pending for the next start", "session", session)
			postpone(session)
		}
	}()
	for len(pending) > 0 {
		pending = slices.DeleteFunc(pending, func(session string) bool { return seed(session, text(session)) })
		if len(pending) == 0 || time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(resumeRetry):
		}
	}
}
