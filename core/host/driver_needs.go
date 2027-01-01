package host

import (
	"cmp"
	"context"
	"io"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/otelexport"
)

const defaultEnqueueTimeout = 2 * time.Second

type driverNeeds struct {
	name        string
	incarnation string
	agent       string
	channel     string
	following   audience.Following
	link        *bridgelink.Link

	messages *clitext.Messages
	warnings io.Writer
	log      *slog.Logger
	language func() i18n.Language
	operator languageSource

	publish     func(contracts.Event)
	quiet       quiet.Gate
	routing     func() noticeroute.Policy
	placeOf     func(surface string) noticeroute.Place
	files       *outfiles.Box
	fileSenders map[string]gateway.FileSender

	gate        budgetGate
	keepsAccess func() bool
	terms       func() modelcatalog.Terms
	signInDesk  *signInDesk
	policy      *compaction.Policy
	percent     func() int

	cursors   live.Cursors
	kept      parkedturns.Store
	sink      sessionSink
	persists  *inflight.Writes
	recalls   *memory.Recalls
	metrics   *metrics.Registry
	telemetry otelexport.Exporter

	relay          mentionRelay
	mentions       func(context.Context, gateway.Inbound) []contracts.TurnMention
	renewLease     func()
	onDayCapParked func()

	queueCapacity  int
	enqueueTimeout time.Duration
}

type budgetGate interface {
	Check(session string) budget.Verdict
}

type noBudgetGate struct{}

func (noBudgetGate) Check(string) budget.Verdict { return budget.Verdict{} }

type mentionRelay func(ctx context.Context, inbound gateway.Inbound) (string, bool, error)

func newDriver(needs driverNeeds) *live.Session {
	needs.queueCapacity = cmp.Or(needs.queueCapacity, turnQueueCapacity)
	needs.enqueueTimeout = cmp.Or(needs.enqueueTimeout, defaultEnqueueTimeout)
	if needs.gate == nil {
		needs.gate = noBudgetGate{}
	}
	if needs.publish == nil {
		needs.publish = func(contracts.Event) {}
	}
	if needs.onDayCapParked == nil {
		needs.onDayCapParked = func() {}
	}
	return live.New(live.Needs{
		Name:        needs.name,
		Incarnation: needs.incarnation,
		Agent:       needs.agent,
		Channel:     needs.channel,
		Following:   needs.following,
		Link:        needs.link,
		Messages:    needs.messages,
		Language:    needs.language,
		Operator:    needs.operator,
		ErrorText:   needs.errorText,
		Publish:     needs.publish,
		Quiet:       needs.quiet,
		Routing:     needs.routing,
		PlaceOf:     needs.placeOf,
		Files:       needs.files,
		Senders:     needs.fileSenders,
		Capacity:    needs.queueCapacity,
		Patience:    needs.enqueueTimeout,
		Kept:        needs.kept,
		DayCap:      needs.onDayCapParked,
		Allowance:   needs.allowance,
		Cursors:     needs.awaitedCursors(),
		Relay:       needs.relay,
		Compaction: live.Compaction{
			Policy:  needs.policy,
			Percent: needs.percent,
			Model:   needs.compactedModel,
			Record:  needs.spending().compactions,
		},
		SignIns:     needs.signInDesk.gateOf(needs.name),
		Book:        needs.openBook(),
		KeepsAccess: needs.keepsAccess,
		Attachments: needs.fetchAttachments,
		Recalled:    needs.settleRecalls,
		Mentions:    needs.mentions,
		Project:     needs.sink.Project,
		Begun:       needs.renewLease,
		Identify:    turn.NewID,
		Counters:    needs.metrics,
		Warn:        needs.warn,
		Now:         time.Now,
		After:       time.After,
		Log:         needs.log,
	})
}

func (needs driverNeeds) errorText(lang i18n.Language, err error) string {
	return errortext.Localize(needs.messages, lang, err).Error()
}

func (needs driverNeeds) warn(lang i18n.Language, cause error, key clitext.Key, params clitext.Params) {
	if cause == nil {
		warnTo(needs.messages, needs.warnings, lang, key, params)
		return
	}
	warnToCaused(needs.messages, needs.warnings, lang, cause, key, params)
}

func (needs driverNeeds) allowance() turn.Allowance {
	return turn.Allowance(needs.gate.Check(needs.name))
}

func (needs driverNeeds) modelNow() modelcatalog.Terms {
	if needs.terms == nil {
		return modelcatalog.Terms{}
	}
	return needs.terms()
}

func (needs driverNeeds) compactedModel() compaction.Model {
	now := needs.modelNow()
	return compaction.Model{Vendor: now.Vendor, Window: now.Window}
}

func (needs driverNeeds) spending() sessionSpending {
	return sessionSpending{session: needs.name, model: needs.modelNow, keep: needs.sink.Usage, log: needs.log}
}

func (needs driverNeeds) fetchAttachments(ctx context.Context, message gateway.Message, hosts map[string]bool) []string {
	return bridge.ResolveAttachments(ctx, Logger(false).With("component", "bridge"), nil, message, needs.name, hosts)
}

func (needs driverNeeds) settleRecalls(event contracts.Event, reply contracts.ReplyEvent) contracts.ReplyEvent {
	needs.recalls.Observe(event)
	reply.Injected = memory.WithoutKeys(reply.Injected)
	return reply
}

func (needs driverNeeds) awaitedCursors() live.Cursors {
	if needs.cursors == nil {
		return nil
	}
	return awaitedCursors{Cursors: needs.cursors, writes: needs.persists}
}

type awaitedCursors struct {
	live.Cursors

	writes *inflight.Writes
}

func (c awaitedCursors) SetReadCursor(session, kind, channel, cursor string, settled ...string) (bool, error) {
	end := c.writes.Begin()
	defer end()
	return c.Cursors.SetReadCursor(session, kind, channel, cursor, settled...)
}
