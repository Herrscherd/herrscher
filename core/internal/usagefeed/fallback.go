package usagefeed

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

// Fallback moves a new session off an account that has nothing left.
type Fallback struct {
	reporter     *usage.Reporter
	timeout      time.Duration
	tokenDefault func(ctx context.Context, person, vendor string) bool
}

func newFallback(reporter *usage.Reporter) *Fallback {
	return &Fallback{reporter: reporter, timeout: balanceTimeout}
}

// FallbackFor returns the fallback cfg turns on, and nil when it turns it off.
func FallbackFor(cfg config.Config, reporter *usage.Reporter, tokenDefault func(ctx context.Context, person, vendor string) bool) *Fallback {
	if !cfg.AccountFallback() {
		return nil
	}
	fallback := newFallback(reporter)
	fallback.tokenDefault = tokenDefault
	return fallback
}

// TokenDefaultOf tells whether the connection of a person for a vendor is chosen in store and holds a token.
func TokenDefaultOf(store *state.State) func(ctx context.Context, person, vendor string) bool {
	return func(ctx context.Context, person, vendor string) bool {
		if _, declared := declaration.Token(vendor); !declared {
			return false
		}
		connID := connection.ChooseDeclared(store, person, vendor)
		return connID != "" && connection.StoredTokens().Holds(ctx, connID)
	}
}

// TokenConnection reports whether person pays vendor through a connection that holds a token.
func (f *Fallback) TokenConnection(ctx context.Context, person, vendor string) bool {
	return f.tokenDefault != nil && f.tokenDefault(ctx, person, vendor)
}

// Balance chooses the account a new session of vendor starts on, instead of planned when it is spent.
func (f *Fallback) Balance(ctx context.Context, vendor, planned string) usage.Choice {
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()
	return f.reporter.Balance(ctx, vendor, planned)
}
