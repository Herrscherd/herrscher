package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

const balanceTimeout = 5 * time.Second

type accountFallback struct {
	reporter     *usage.Reporter
	timeout      time.Duration
	tokenDefault func(ctx context.Context, person, vendor string) bool
}

func newAccountFallback(reporter *usage.Reporter) *accountFallback {
	return &accountFallback{reporter: reporter, timeout: balanceTimeout}
}

func accountFallbackFor(cfg config.Config, reporter *usage.Reporter, tokenDefault func(ctx context.Context, person, vendor string) bool) *accountFallback {
	if !cfg.AccountFallback() {
		return nil
	}
	fallback := newAccountFallback(reporter)
	fallback.tokenDefault = tokenDefault
	return fallback
}

func tokenDefaultOf(store *state.State) func(ctx context.Context, person, vendor string) bool {
	return func(ctx context.Context, person, vendor string) bool {
		if _, declared := declaration.Token(vendor); !declared {
			return false
		}
		connID := connection.ChooseDeclared(store, person, vendor)
		return connID != "" && connection.StoredTokens().Holds(ctx, connID)
	}
}

func (f *accountFallback) TokenConnection(ctx context.Context, person, vendor string) bool {
	return f.tokenDefault != nil && f.tokenDefault(ctx, person, vendor)
}

func (f *accountFallback) Balance(ctx context.Context, vendor, planned string) usage.Choice {
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()
	return f.reporter.Balance(ctx, vendor, planned)
}
