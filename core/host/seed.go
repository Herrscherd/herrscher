package host

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

const seedConsolidateTimeout = 60 * time.Second

const seedMaxTurnTimeout = 30 * time.Minute

const oneShotTurns = 1

const seedTurnTimeout = 120 * time.Second

const seedJoinGrace = 2 * time.Second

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
	memories        memorySource
	joinGrace       time.Duration
	holder          launchenv.Holder
	turnWaits       *signInWaits
}

func (r oneShotSeedRuntime) grace() time.Duration {
	if r.joinGrace <= 0 {
		return seedJoinGrace
	}
	return r.joinGrace
}

func (r oneShotSeedRuntime) backendFactory() func(context.Context, state.Session) (contracts.Backend, error) {
	if r.backend != nil {
		return r.backend
	}
	return func(ctx context.Context, sess state.Session) (contracts.Backend, error) {
		return newSeedBackendWithToken(ctx, r.messages, sess, nil, r.models, newLimitsCache(), "", sessionMCPConfig{}, r.holder)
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

type seedCommandForwarder func(context.Context, string, []string) (string, bool, error)

func runOneShotSeedCommand(ctx context.Context, hostState *state.State, name, task, turnID string, runtime oneShotSeedRuntime, layout RuntimeLayout, instID string, forward seedCommandForwarder) (string, error) {
	if forward != nil {
		argv := append([]string{nsSession, verbSeed, "--name", name}, cli.FlagArg("task", task)...)
		argv = append(argv, "--turn-id", turnID)
		if runtime.timeout > 0 {
			argv = append(argv, "--timeout", runtime.timeout.String())
		}
		if reply, handled, err := forward(ctx, daemonlink.CommandTarget(layout, instID), argv); handled {
			return reply, err
		}
	}
	return runOneShotSeedIDWithRuntime(ctx, hostState, name, task, turnID, runtime)
}

func runOneShotSeedIDWithRuntime(ctx context.Context, store *state.State, name, task, turnID string, runtime oneShotSeedRuntime) (string, error) {
	sess, ok := store.FindSession(name)
	if !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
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
		closeAll(owned)
		return "", err
	}
	bridgeJoined := false
	defer func() {
		if bridgeJoined {
			closeAll(owned)
		}
	}()
	seedCtx, cancel := context.WithTimeout(ctx, oneShotTurnTimeout(runtime))
	defer cancel()
	toBridge := make(chan contracts.Event, 1)
	bridgeIn := make(chan contracts.Event)
	fromBridge := make(chan contracts.Event, bridgeEventBuffer)
	oneShot := runtime.persists
	gate := newSeedGate(runtime.messages, sess.Name, runtime.warnings, runtime.languageOf(sess))
	policy, percent := runtime.sessions.compactionOf(sess.Name)
	terms := knownTermsOfSessions(runtime.models)
	driver := newDriver(driverNeeds{
		name:        sess.Name,
		incarnation: sess.Incarnation,
		agent:       sess.Agent,
		link:        bridgelink.New(toBridge, fromBridge),
		messages:    runtime.messages,
		warnings:    runtime.warnings,
		log:         obs.Stderr(false),
		language:    func() i18n.Language { return knownSessionLanguage(sess) },
		publish:     runtime.publisherThrough(gate, sess),
		files:       outfiles.NewBox(outfiles.Needs{Log: slog.Default()}),
		terms:       func() modelcatalog.Terms { return terms(sess) },
		policy:      policy,
		percent:     percent,
		sink:        runtime.sinkThrough(gate, sess),
		persists:    oneShot,
		recalls:     runtime.sessions.recallLedger(),
		telemetry:   runtime.sessions.telemetryExporter(),
		renewLease:  func() { runtime.sessions.renewLease(sess.Name) },
	})
	forgetDriver := runtime.sessions.watched(driver)
	defer forgetDriver()
	defer awaitOneShotWrites(runtime.messages, oneShot, runtime.warnings, runtime.languageOf(sess))
	defer gate.shut()
	pumpCtx, pumpCancel := context.WithCancel(seedCtx)
	defer pumpCancel()
	pumpDone := make(chan struct{})
	go func() { defer close(pumpDone); driver.Engine.Run(pumpCtx) }()

	forwardCtx, stopForward := context.WithCancel(seedCtx)
	defer stopForward()
	go forwardToBridge(forwardCtx, toBridge, bridgeIn)

	bridgeCtx, stopBridge := context.WithCancel(seedCtx)
	defer stopBridge()
	bridgeErr := make(chan error, 1)
	go runOneShotBridge(bridgeCtx, cancel, sess, orch, runtime, bridgeIn, fromBridge, bridgeErr)

	grace := runtime.grace()
	stopSeedWork := func() {
		pumpCancel()
		if !joinWithin(pumpDone, grace) {
			slog.Warn("seed pump outlived its grace", "session", sess.Name)
		}
		stopForward()
	}
	reply, replyErr := driver.Backlog.Ask(seedCtx, backlog.Seed{Task: task, TurnID: turnID, From: authz.PrincipalFrom(ctx).Session})
	if replyErr == nil {
		driver.Engine.AwaitRest(seedCtx)
	}
	stopSeedWork()
	joined, bridgeRunErr := endBridge(seedCtx, bridgeErr, grace, stopBridge)
	if !joined {
		warnLive(runtime.messages, runtime.warnings, runtime.languageOf(sess), clitext.WarnSeedBridgeUnjoined, map[string]any{clitext.ParamGrace: grace.String()})
		go closeWhenBridgeEnds(bridgeErr, owned)
		if replyErr != nil {
			return "", replyErr
		}
		return reply, nil
	}
	bridgeJoined = true
	if err := seedReplyError(replyErr, bridgeRunErr); err != nil {
		return "", err
	}
	consolidateOneShot(ctx, orch, gate, sess, runtime.messages, runtime.warnings, runtime.languageOf(sess))
	return reply, nil
}

func closeWhenBridgeEnds(bridgeErr <-chan error, owned []io.Closer) {
	obs.LogCleanup(<-bridgeErr)
	closeAll(owned)
}

func closeAll(closers []io.Closer) {
	for _, closer := range closers {
		if closer != nil {
			obs.CloseRead(closer)
		}
	}
}

func seedReplyError(replyErr, bridgeRunErr error) error {
	if replyErr != nil {
		if stoppedByItself(bridgeRunErr) && endedWithTheBridge(replyErr) {
			return bridgeRunErr
		}
		return replyErr
	}
	if reportsFailedTurn(bridgeRunErr) {
		return bridgeRunErr
	}
	return nil
}

func stoppedByItself(bridgeRunErr error) bool {
	return bridgeRunErr != nil && !errors.Is(bridgeRunErr, context.Canceled)
}

func endedWithTheBridge(replyErr error) bool {
	return errors.Is(replyErr, backlog.ErrTimeout) || errors.Is(replyErr, backlog.ErrAbandoned)
}

func awaitOneShotWrites(messages *clitext.Messages, persists *inflight.Writes, warnings io.Writer, lang languageSource) {
	persists.Await(func(grace time.Duration) {
		warnLive(messages, warnings, lang, clitext.WarnPersistOverrun, map[string]any{clitext.ParamGrace: grace.String()})
	})
}

func oneShotTurnTimeout(runtime oneShotSeedRuntime) time.Duration {
	if runtime.timeout <= 0 {
		return seedTurnTimeout
	}
	return runtime.timeout
}

func (r oneShotSeedRuntime) publisherThrough(gate *seedGate, sess state.Session) func(contracts.Event) {
	if r.publish == nil {
		return nil
	}
	return func(event contracts.Event) {
		if event.T == eventwire.EventApprovalAnswered || event.T == eventwire.EventQueue {
			r.publish(sess.Name, event)
			return
		}
		gate.admit(clitext.SeedLateEvent, func() { r.publish(sess.Name, event) })
	}
}

func (r oneShotSeedRuntime) sinkThrough(gate *seedGate, sess state.Session) sessionSink {
	var sink sessionSink
	if r.record != nil {
		sink.Transcript = func(entry transcripts.Entry) error {
			var err error
			gate.admit(clitext.SeedLateTranscript, func() { err = r.record(sess.Name, entry) })
			return err
		}
	}
	if r.recordUsage != nil {
		sink.Usage = func(turnCtx context.Context, records []usage.Record) {
			gate.admit(clitext.SeedLateUsage, func() { r.recordUsage(turnCtx, sess, records) })
		}
	}
	sink.Marks = r.marksThrough(gate, sess.Name)
	return sink
}

func (r oneShotSeedRuntime) marksThrough(gate *seedGate, session string) seedMarks {
	var marks seedMarks
	if r.resume != nil {
		marks.resume = func(token string) {
			gate.admit(clitext.SeedLateResume, func() { r.resume(session, token) })
		}
	}
	if r.clearTaskDone != nil {
		marks.opened = func() { r.clearTaskDone(session) }
	}
	marks.waits = r.turnWaits
	marks.session = session
	return marks
}

type seedMarks struct {
	opened  func()
	resume  func(token string)
	waits   *signInWaits
	session string
}

func (m seedMarks) Opened(context.Context, string, string) {
	m.waits.clear(m.session)
	if m.opened != nil {
		m.opened()
	}
}

func (m seedMarks) Finished(_, token string) {
	m.waits.clear(m.session)
	m.keep(token)
}

func (m seedMarks) Failed(string) {
	m.waits.fail(m.session, time.Now())
}

func (m seedMarks) Interrupted(_, token string) {
	m.keep(token)
}

func (seedMarks) Settled(string) {}

func (m seedMarks) keep(token string) {
	if token != "" && m.resume != nil {
		m.resume(token)
	}
}

func forwardToBridge(ctx context.Context, from <-chan contracts.Event, bridgeIn chan<- contracts.Event) {
	defer close(bridgeIn)
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-from:
			select {
			case bridgeIn <- event:
			case <-ctx.Done():
				return
			}
		}
	}
}

func runOneShotBridge(ctx context.Context, cancel context.CancelFunc, sess state.Session, orch contracts.Orchestrator, runtime oneShotSeedRuntime, toBridge, fromBridge chan contracts.Event, bridgeErr chan<- error) {
	if runtime.asked != nil {
		ctx = contracts.WithApprovalAsker(ctx, runtime.asked.Asker(sess.Name, consent.HookBound))
	}
	dir := seedRunDir(sess)
	bridgeLog := Logger(false).With("component", "bridge")
	session := bridge.Session{
		Channel: sess.ChannelID,
		Dir:     dir,
		Budgets: BridgeBudgets(DefaultAgentsRoot(), sess.Agent),
		Skills:  BridgeSkills(ctx, DefaultStatePath(), dir, sess.Name),
	}
	err := bridge.RunUntilClosed(ctx, bridgeLog, session, func(string) (contracts.Backend, error) {
		return runtime.backendFactory()(ctx, sess)
	}, orch, toBridge, fromBridge)
	bridgeErr <- err
	if cancelsSeed(err) && ctx.Err() == nil {
		cancel()
	}
}

func cancelsSeed(err error) bool {
	return err != nil && !reportsFailedTurn(err)
}

func reportsFailedTurn(err error) bool {
	_, failedTurn := errors.AsType[*bridge.TurnFailedError](err)
	return failedTurn
}

func joinWithin(done <-chan struct{}, grace time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(grace):
		return false
	}
}

func bridgeEndWithin(ctx context.Context, bridgeErr <-chan error, grace time.Duration) (bool, error) {
	select {
	case err := <-bridgeErr:
		return true, err
	case <-time.After(grace):
		return false, nil
	case <-ctx.Done():
		return false, nil
	}
}

func endBridge(ctx context.Context, bridgeErr <-chan error, grace time.Duration, stop func()) (bool, error) {
	if ended, err := bridgeEndWithin(ctx, bridgeErr, grace); ended {
		return true, err
	}
	stop()
	return bridgeEndWithin(context.WithoutCancel(ctx), bridgeErr, grace)
}

func (r oneShotSeedRuntime) languageOf(sess state.Session) languageSource {
	if r.sessionLanguage != nil {
		return r.sessionLanguage(sess.Name)
	}
	return func() i18n.Language { return knownSessionLanguage(sess) }
}

func cadenceConsolidatedTheOneShot(every int) bool {
	return every > 0 && oneShotTurns%every == 0
}

func consolidateOneShot(ctx context.Context, orch contracts.Orchestrator, gate *seedGate, sess state.Session, messages *clitext.Messages, warn io.Writer, lang languageSource) {
	if orch == nil || cadenceConsolidatedTheOneShot(sess.ConsolidateEvery) {
		return
	}
	gate.shut()
	consCtx, consCancel := context.WithTimeout(ctx, seedConsolidateTimeout)
	started := time.Now()
	err := orch.Consolidate(consCtx)
	consCancel()
	if err != nil {
		warnToCaused(messages, warn, lang(), err, clitext.SeedConsolidate, map[string]any{clitext.ParamName: sess.Name, "Elapsed": time.Since(started).Round(time.Millisecond).String()})
	}
}
