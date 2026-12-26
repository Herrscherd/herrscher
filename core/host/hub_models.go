package host

import (
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type sessionTerms func(session state.Session) (modelcatalog.Terms, error)

func termsOfSessions(models *modelcatalog.Discovery) sessionTerms {
	resolve := models.Terms(contracts.Default.Backends())
	return func(session state.Session) (modelcatalog.Terms, error) {
		return resolve(session.Vendor, sessionModel(session))
	}
}

func knownTermsOfSessions(models *modelcatalog.Discovery) func(state.Session) modelcatalog.Terms {
	resolve := termsOfSessions(models)
	return func(session state.Session) modelcatalog.Terms {
		terms, err := resolve(session)
		if err != nil {
			return modelcatalog.Terms{Vendor: session.Vendor, Model: sessionModel(session)}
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
			warnings.warnOnce(sessionModel(session), err)
		}
		return terms
	}
}

func sessionModel(session state.Session) string {
	if session.ModelID != "" {
		return session.ModelID
	}
	return launchcmd.Model(session.Cmd)
}

func sessionEffort(s state.Session) string {
	return launchcmd.Effort(s.Cmd)
}
