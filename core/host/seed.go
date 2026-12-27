package host

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent/provision"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/oneshot"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

var errSeedWithoutApprovalDesk = localized.NewSentinel(clitext.HostFaultSeedWithoutApprovalDesk, "the seed runtime has no approval desk")

type oneShotSeedRuntime struct {
	messages *clitext.Messages

	warnings        io.Writer
	sessionLanguage func(name string) languageSource
	publish         func(session string, event contracts.Event)
	record          func(session string, entry transcripts.Entry) error
	recordUsage     func(ctx context.Context, sess state.Session, records []usage.Record)
	resume          func(session, token string)
	clearTaskDone   func(session string)
	timeout         time.Duration
	backend         func(context.Context, state.Session) (contracts.Backend, error)
	models          *modelcatalog.Discovery
	sessions        *sessionTable
	asked           *consent.Broker
	localRun        bool
	persists        *inflight.Writes
	memories        memorylink.Source
	joinGrace       time.Duration
	holder          launchenv.Holder
	turnWaits       *signinwait.Failures
}

func (r oneShotSeedRuntime) backendFactory() func(context.Context, state.Session) (contracts.Backend, error) {
	if r.backend != nil {
		return r.backend
	}
	return func(ctx context.Context, sess state.Session) (contracts.Backend, error) {
		return newSeedBackendWithToken(ctx, r.messages, sess, nil, r.models, newLimitsCache(), "", provision.SessionConfig{}, r.holder)
	}
}

type oneShotSeedRuntimeKey struct{}

func withOneShotSeedRuntime(ctx context.Context, provide func() oneShotSeedRuntime) context.Context {
	return context.WithValue(ctx, oneShotSeedRuntimeKey{}, provide)
}

func oneShotSeedRuntimeFrom(ctx context.Context, sessions *sessionTable) oneShotSeedRuntime {
	provide, ok := ctx.Value(oneShotSeedRuntimeKey{}).(func() oneShotSeedRuntime)
	if !ok {
		return oneShotSeedRuntime{messages: sessions.messages, persists: sessions.oneShotPersists(), memories: sessions.memories, localRun: true, turnWaits: sessions.turnWaits}
	}
	return provide()
}

func runOneShotSeedIDWithRuntime(ctx context.Context, store *state.State, name, task, turnID string, runtime oneShotSeedRuntime) (string, error) {
	sess, ok := store.FindSession(name)
	if !ok {
		return "", &roster.NotFoundError{Name: name}
	}
	if sess.Archived {
		return "", errSeedArchivedSession
	}
	if err := requireApprovalDesk(runtime); err != nil {
		return "", err
	}
	if runtime.holder == nil {
		runtime.holder = connection.NewStanding(store, time.Now)
	}
	if runtime.clearTaskDone == nil {
		runtime.clearTaskDone = clearTaskDoneIn(store)
	}
	memProject, _ := sess.MemoryRoots()
	orch, release, err := seedOrchestrator(ctx, runtime.memories, sess, store.ProjectGoverned(memProject), store.ExecutionDefaults().LearnedSkills)
	if err != nil {
		return "", LocalizeError(runtime.messages, runtime.languageOf(sess)(), err)
	}
	return runOneShotSeedWithIDRuntime(ctx, sess, task, turnID, orch, runtime, release)
}

func clearTaskDoneIn(store *state.State) func(session string) {
	return func(session string) {
		if err := store.SetTaskDone(session, false); err != nil {
			slog.Warn("task done mark not cleared", "session", session, "err", err)
		}
	}
}

func requireApprovalDesk(runtime oneShotSeedRuntime) error {
	if runtime.asked == nil && !runtime.localRun {
		return errSeedWithoutApprovalDesk
	}
	return nil
}

func runOneShotSeedWithIDRuntime(ctx context.Context, sess state.Session, task, turnID string, orch contracts.Orchestrator, runtime oneShotSeedRuntime, memory ...io.Closer) (string, error) {
	owned := append([]io.Closer{orch}, memory...)
	if err := requireApprovalDesk(runtime); err != nil {
		for _, closer := range owned {
			if closer != nil {
				obs.CloseRead(closer)
			}
		}
		return "", err
	}
	asked := oneshot.Turn{
		Session:          sess.Name,
		ConsolidateEvery: sess.ConsolidateEvery,
		Seed:             backlog.Seed{Task: task, TurnID: turnID, From: authz.PrincipalFrom(ctx).Session},
	}
	needs := oneshot.Needs{
		Warn: runtime.warn(sess),
		Open: func(link *bridgelink.Link, gate *oneshot.Gate) (*live.Session, func()) {
			return runtime.open(sess, link, gate)
		},
		Answer: func(ctx context.Context, toBridge, fromBridge chan contracts.Event) error {
			return runtime.answer(ctx, sess, orch, toBridge, fromBridge)
		},
		Owned:     owned,
		Writes:    runtime.persists,
		Timeout:   runtime.timeout,
		JoinGrace: runtime.joinGrace,
	}
	if orch != nil {
		needs.Consolidate = orch.Consolidate
	}
	return oneshot.Run(ctx, asked, needs)
}

func (r oneShotSeedRuntime) open(sess state.Session, link *bridgelink.Link, gate *oneshot.Gate) (*live.Session, func()) {
	policy, percent := r.sessions.compactionOf(sess.Name)
	terms := knownTermsOfSessions(r.models)
	driver := newDriver(driverNeeds{
		name:        sess.Name,
		incarnation: sess.Incarnation,
		agent:       sess.Agent,
		link:        link,
		messages:    r.messages,
		warnings:    r.warnings,
		log:         obs.Stderr(false),
		language:    sess.SpokenLanguage,
		publish:     r.publisherThrough(gate, sess),
		files:       outfiles.NewBox(outfiles.Needs{Log: slog.Default()}),
		terms:       func() modelcatalog.Terms { return terms(sess) },
		policy:      policy,
		percent:     percent,
		sink:        r.sinkThrough(gate, sess),
		persists:    r.persists,
		recalls:     r.sessions.recallLedger(),
		telemetry:   r.sessions.telemetryExporter(),
		renewLease:  func() { r.sessions.renewLease(sess.Name) },
	})
	return driver, r.sessions.watched(driver)
}

func (r oneShotSeedRuntime) publisherThrough(gate *oneshot.Gate, sess state.Session) func(contracts.Event) {
	if r.publish == nil {
		return nil
	}
	return gate.Events(func(event contracts.Event) { r.publish(sess.Name, event) })
}

func (r oneShotSeedRuntime) sinkThrough(gate *oneshot.Gate, sess state.Session) sessionSink {
	marks := oneshot.Marks{Session: sess.Name, Waits: r.turnWaits}
	if r.resume != nil {
		marks.Resume = gate.Tokens(func(token string) { r.resume(sess.Name, token) })
	}
	if r.clearTaskDone != nil {
		marks.Begun = func() { r.clearTaskDone(sess.Name) }
	}
	sink := sessionSink{Marks: marks}
	if r.record != nil {
		sink.Transcript = gate.Lines(func(entry transcripts.Entry) error { return r.record(sess.Name, entry) })
	}
	if r.recordUsage != nil {
		sink.Usage = oneshot.Spending(gate, func(ctx context.Context, records []usage.Record) { r.recordUsage(ctx, sess, records) })
	}
	return sink
}

func (r oneShotSeedRuntime) answer(ctx context.Context, sess state.Session, orch contracts.Orchestrator, toBridge, fromBridge chan contracts.Event) error {
	if r.asked != nil {
		ctx = contracts.WithApprovalAsker(ctx, r.asked.Asker(sess.Name, consent.HookBound))
	}
	dir := seedRunDir(sess)
	session := bridge.Session{
		Channel: sess.ChannelID,
		Dir:     dir,
		Budgets: BridgeBudgets(DefaultAgentsRoot(), sess.Agent),
		Skills:  BridgeSkills(ctx, DefaultStatePath(), dir, sess.Name),
	}
	return bridge.RunUntilClosed(ctx, Logger(false).With("component", "bridge"), session, func(string) (contracts.Backend, error) {
		return r.backendFactory()(ctx, sess)
	}, orch, toBridge, fromBridge)
}

func (r oneShotSeedRuntime) warn(sess state.Session) oneshot.Warn {
	return func(cause error, key clitext.Key, params clitext.Params) {
		if cause != nil {
			warnLiveCaused(r.messages, r.warnings, r.languageOf(sess), cause, key, params)
			return
		}
		warnLive(r.messages, r.warnings, r.languageOf(sess), key, params)
	}
}

func (r oneShotSeedRuntime) languageOf(sess state.Session) languageSource {
	if r.sessionLanguage != nil {
		return r.sessionLanguage(sess.Name)
	}
	return sess.SpokenLanguage
}
