package host

import (
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type sessionTerms func(session state.Session) (modelcatalog.Terms, error)

func termsOfSessions(models *modelcatalog.Discovery) sessionTerms {
	resolve := models.Terms(contracts.Default.Backends())
	return func(session state.Session) (modelcatalog.Terms, error) {
		return resolve(session.Vendor, session.LaunchedModel())
	}
}

func knownTermsOfSessions(models *modelcatalog.Discovery) func(state.Session) modelcatalog.Terms {
	resolve := termsOfSessions(models)
	return func(session state.Session) modelcatalog.Terms {
		terms, err := resolve(session)
		if err != nil {
			return modelcatalog.Terms{Vendor: session.Vendor, Model: session.LaunchedModel()}
		}
		return terms
	}
}

type unresolvedWarnings struct {
	session string
	mu      sync.Mutex
	warned  map[string]bool
}

func (w *unresolvedWarnings) warnOnce(modelID string, err error) {
	w.mu.Lock()
	if w.warned[modelID] {
		w.mu.Unlock()
		return
	}
	w.warned[modelID] = true
	w.mu.Unlock()
	slog.Warn("session model no longer resolves, its context window and cost estimate fall back to the defaults",
		"session", w.session, "model", modelID, "err", err)
}

func liveModelTerms(store *state.State, models *modelcatalog.Discovery, name string) func() modelcatalog.Terms {
	warnings := &unresolvedWarnings{session: name, warned: make(map[string]bool)}
	return func() modelcatalog.Terms {
		session, ok := store.FindSession(name)
		if !ok {
			return modelcatalog.Terms{}
		}
		terms, err := termsOfSessions(models)(session)
		if err != nil {
			warnings.warnOnce(session.LaunchedModel(), err)
		}
		return terms
	}
}

func windowsOfSessions(models *modelcatalog.Discovery) func() sessionview.WindowOf {
	return func() sessionview.WindowOf {
		terms := knownTermsOfSessions(models)
		return func(session state.Session) int { return terms(session).Window }
	}
}
