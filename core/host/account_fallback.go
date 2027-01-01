package host

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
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
		return connID != "" && storedTokens().Holds(ctx, connID)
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

func gatewayOfSession(gws []Deps, current home.Ref, gateways []string) (Deps, bool) {
	if len(gateways) != 1 {
		return gatewayForHome(gws, current)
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
	socket     *sessionNotices
	quiet      quiet.Gate
	routes     func() noticeroute.Policy
	delivering *sync.WaitGroup
}

func newGatewayNotices(gateways []Deps, socket *sessionNotices) gatewayNotices {
	return gatewayNotices{gateways: gateways, socket: socket, delivering: &sync.WaitGroup{}}
}

func (r gatewayNotices) withQuiet(gate quiet.Gate) gatewayNotices {
	r.quiet = gate
	return r
}

func (r gatewayNotices) withRoutes(routes func() noticeroute.Policy) gatewayNotices {
	r.routes = routes
	return r
}

func (r gatewayNotices) cutByRoutes(notice contracts.Notice, kind string) bool {
	if r.routes == nil {
		return false
	}
	return !r.routes().Admits(notice, kind)
}

func (r gatewayNotices) Wait() {
	r.delivering.Wait()
}

func (r gatewayNotices) Notify(ctx context.Context, session string, current home.Ref, gateways []string, channelID string, lang i18n.Language, notice contracts.Notice) {
	r.socket.Announce(session, notice)
	if r.quiet.Holds(notice, false) || len(r.gateways) == 0 {
		return
	}
	gateway, ok := gatewayOfSession(r.gateways, current, gateways)
	if !ok {
		slog.Warn("account notice dropped, no gateway for the home", "code", notice.Code)
		return
	}
	sink, ok := gateway.Gateway.(contracts.NoticeSink)
	if !ok {
		slog.Warn("account notice dropped, gateway has no notice sink", "code", notice.Code)
		return
	}
	kind := gateway.Gateway.Manifest().Kind
	if r.cutByRoutes(notice, kind) {
		return
	}
	conv := contracts.Conversation{Gateway: kind, ID: channelID}
	r.delivering.Add(1)
	go func() {
		defer r.delivering.Done()
		r.deliver(ctx, sink, conv, lang, notice)
	}()
}

func (r gatewayNotices) deliver(ctx context.Context, sink contracts.NoticeSink, conv contracts.Conversation, lang i18n.Language, notice contracts.Notice) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), delivery.NoticeWait)
	defer cancel()
	if _, err := sink.Notify(ctx, conv, lang, notice); err != nil && !errors.Is(err, contracts.ErrNoticeFallbackPosted) {
		slog.Warn("account notice not rendered by the gateway", "code", notice.Code, "err", err)
	}
}
