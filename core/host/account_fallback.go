package host

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

const balanceTimeout = 5 * time.Second

type accountFallback struct {
	source       *usageSource
	gateways     []Deps
	timeout      time.Duration
	tokenDefault func(ctx context.Context, person, vendor string) bool
}

func newAccountFallback(source *usageSource, gateways []Deps) *accountFallback {
	return &accountFallback{source: source, gateways: gateways, timeout: balanceTimeout}
}

func accountFallbackFor(cfg config.Config, source *usageSource, gateways []Deps, tokenDefault func(ctx context.Context, person, vendor string) bool) *accountFallback {
	if !cfg.AccountFallback() {
		return nil
	}
	fallback := newAccountFallback(source, gateways)
	fallback.tokenDefault = tokenDefault
	return fallback
}

func tokenDefaultOf(store *state.State) func(ctx context.Context, person, vendor string) bool {
	return func(ctx context.Context, person, vendor string) bool {
		if _, declared := declaration.Token(vendor); !declared {
			return false
		}
		connID := chooseConnection(store, person, vendor, declaredConnections(store))
		return connID != "" && holdsStoredToken(ctx, connID)
	}
}

func declaredConnections(store *state.State) map[string]bool {
	live := make(map[string]bool)
	for _, mark := range store.SnapshotConnectionMarks() {
		if mark.Declared {
			live[mark.ID] = true
		}
	}
	return live
}

// TokenConnection reports whether the connection chosen for person and vendor holds a stored token.
func (f *accountFallback) TokenConnection(ctx context.Context, person, vendor string) bool {
	return f.tokenDefault != nil && f.tokenDefault(ctx, person, vendor)
}

// Balance picks the account of vendor a new session runs on, starting from the planned one.
func (f *accountFallback) Balance(ctx context.Context, vendor, planned string) usage.Choice {
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()
	return usage.ChooseAccount(planned, f.readVendor(ctx, vendor))
}

func (f *accountFallback) readVendor(ctx context.Context, vendor string) []usage.AccountLimits {
	targets := slices.DeleteFunc(f.source.targets(usageQuery{}), func(target usage.Target) bool {
		return target.Vendor != vendor
	})
	return f.source.limits.Read(ctx, defaultFirst(targets))
}

func defaultFirst(targets []usage.Target) []usage.Target {
	if !slices.ContainsFunc(targets, func(target usage.Target) bool { return target.Default }) {
		for index := range targets {
			if targets[index].Account == "" {
				targets[index].Default = true
			}
		}
	}
	slices.SortStableFunc(targets, func(left, right usage.Target) int {
		switch {
		case left.Default == right.Default:
			return 0
		case left.Default:
			return -1
		default:
			return 1
		}
	})
	return targets
}

func gatewayOfSession(gws []Deps, home state.HomeRef, gateways []string) (Deps, bool) {
	if len(gateways) != 1 {
		return gatewayForHome(gws, home)
	}
	for _, dep := range gws {
		if dep.Gateway != nil && dep.Gateway.Manifest().Kind == gateways[0] {
			return dep, true
		}
	}
	return Deps{}, false
}

type gatewayNotices struct {
	gateways   []Deps
	delivering *sync.WaitGroup
}

func newGatewayNotices(gateways []Deps) gatewayNotices {
	return gatewayNotices{gateways: gateways, delivering: &sync.WaitGroup{}}
}

// Wait blocks until every notice handed to Notify has been delivered or dropped.
func (r gatewayNotices) Wait() {
	r.delivering.Wait()
}

// Notify delivers notice to the gateway that owns home, in the background.
func (r gatewayNotices) Notify(ctx context.Context, home state.HomeRef, gateways []string, channelID string, lang i18n.Language, notice contracts.Notice) {
	gateway, ok := gatewayOfSession(r.gateways, home, gateways)
	if !ok {
		slog.Warn("account notice dropped, no gateway for the home", "code", notice.Code)
		return
	}
	sink, ok := gateway.Gateway.(contracts.NoticeSink)
	if !ok {
		slog.Warn("account notice dropped, gateway has no notice sink", "code", notice.Code)
		return
	}
	conv := contracts.Conversation{Gateway: gateway.Gateway.Manifest().Kind, ID: channelID}
	r.delivering.Add(1)
	go func() {
		defer r.delivering.Done()
		r.deliver(ctx, sink, conv, lang, notice)
	}()
}

func (r gatewayNotices) deliver(ctx context.Context, sink contracts.NoticeSink, conv contracts.Conversation, lang i18n.Language, notice contracts.Notice) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), noticeTimeout)
	defer cancel()
	if _, err := sink.Notify(ctx, conv, lang, notice); err != nil && !errors.Is(err, contracts.ErrNoticeFallbackPosted) {
		slog.Warn("account notice not rendered by the gateway", "code", notice.Code, "err", err)
	}
}
