package host

import (
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
	"github.com/Herrscherd/herrscher/core/localized"
)

type liveSession struct {
	incarnation string
	cancel      context.CancelFunc
	done        <-chan struct{}
	released    <-chan struct{}
	release     func()
	gateways    []string
}

var errHubClosed = localized.NewSentinel(clitext.HostFaultHubClosed, "the daemon is shutting down and starts no session")

func (h *hub) goLive(ctx context.Context, sess state.Session) error {
	h.lifecycle.Lock()
	defer h.releaseLifecycle()
	return h.goLiveLocked(ctx, sess)
}

func (h *hub) goLiveStarted(ctx context.Context, sess state.Session, persist func() error) error {
	retired, err := h.goLiveAndPersist(ctx, sess, persist)
	if retired {
		h.forget(sess.Name)
	}
	return err
}

func (h *hub) goLiveAndPersist(ctx context.Context, sess state.Session, persist func() error) (bool, error) {
	batch, err := h.goLiveAndPersistLocked(ctx, sess, persist)
	batch.await(h)
	return len(batch.retired) > 0, err
}

func (h *hub) goLiveAndPersistLocked(ctx context.Context, sess state.Session, persist func() error) (retiredBatch, error) {
	h.lifecycle.Lock()
	defer h.releaseLifecycle()
	batch := h.newBatch()
	wasLive := h.isLive(sess.Name)
	if err := h.goLiveLocked(ctx, sess); err != nil {
		return batch, err
	}
	if err := persist(); err != nil {
		if !wasLive {
			batch.retired = h.retireLocked(sess.Name, batch.window)
		}
		return batch, err
	}
	retired, err := h.startBridgeLocked(sess, wasLive, h.teardownGrace)
	batch.retired = retired
	return batch, err
}

func (h *hub) goLiveBridged(ctx context.Context, sess state.Session) error {
	batch, err := h.goLiveBridgedDeferred(ctx, sess)
	batch.await(h)
	return err
}

func (h *hub) goLiveBridgedDeferred(ctx context.Context, sess state.Session) (retiredBatch, error) {
	h.lifecycle.Lock()
	defer h.releaseLifecycle()
	batch := h.newBatch()
	retired, err := h.goLiveBridgedLocked(ctx, sess, batch.window)
	h.journalStart(sess.Name, err)
	batch.retired = retired
	return batch, err
}

func (h *hub) goLiveBridgedLocked(ctx context.Context, sess state.Session, window inflight.Window) ([]retirement, error) {
	retired, err := h.goLiveBridgedOnce(ctx, sess, window)
	if errors.Is(err, supervisor.ErrStillStopping) && h.stoppingBridge(sess.Name) == nil {
		again, retryErr := h.goLiveBridgedOnce(ctx, sess, window)
		retired, err = append(retired, again...), retryErr
	}
	if settled := h.stoppingBridge(sess.Name); errors.Is(err, supervisor.ErrStillStopping) && settled != nil {
		h.relaunchWhenSettled(ctx, sess.Name, settled)
	}
	return retired, err
}

func (h *hub) goLiveBridgedOnce(ctx context.Context, sess state.Session, window inflight.Window) ([]retirement, error) {
	wasLive := h.isLive(sess.Name)
	if err := h.goLiveLocked(ctx, sess); err != nil {
		return nil, err
	}
	retired, err := h.startBridgeLocked(sess, wasLive, 0)
	if err != nil {
		return retired, err
	}
	return append(retired, h.retireIfArchivedLocked(sess.Name, window)...), nil
}

func (h *hub) retireIfArchivedLocked(name string, window inflight.Window) []retirement {
	sess, ok := h.st.FindSession(name)
	if !ok || !sess.Archived {
		return nil
	}
	retired := h.retireLocked(name, window)
	h.forget(name)
	return retired
}

func (h *hub) retireLocked(name string, window inflight.Window) []retirement {
	running, dropped := h.dropLocked(name, nil)
	if !dropped {
		return nil
	}
	halted := h.haltBridgeWithin(name, window)
	return []retirement{{name: name, live: running, haltOverran: !halted}}
}

func (h *hub) forgetGoneRefusalsLocked() {
	for name, incarnation := range h.refused {
		if sess, ok := h.st.FindSession(name); !ok || sess.Incarnation != incarnation {
			delete(h.refused, name)
		}
	}
}

func (h *hub) journalStart(name string, err error) {
	if errors.Is(err, errHubClosed) {
		return
	}
	lang := h.sessionLanguageSource(name)()
	incarnation := h.incarnationOf(name)
	refusedIncarnation, known := h.refused[name]
	refused := known && refusedIncarnation == incarnation
	switch {
	case err == nil && refused:
		delete(h.refused, name)
		h.deferWarning(h.messages.For(lang).Text(clitext.WarnSessionStartRecovered, map[string]any{clitext.ParamName: name}))
	case err != nil && !refused:
		if h.refused == nil {
			h.refused = make(map[string]string)
		}
		h.refused[name] = incarnation
		h.deferWarning(h.messages.CausedText(lang, err, clitext.WarnSessionStart, map[string]any{clitext.ParamName: name}))
	}
}

func (h *hub) deferWarning(text string) {
	h.deferred = append(h.deferred, h.sink.Enqueue([]byte(text+"\n")))
}

func (h *hub) releaseLifecycle() {
	pending := h.deferred
	h.deferred = nil
	h.lifecycle.Unlock()
	budget, stop := warnsink.Budget(h.warnBudget)
	defer stop()
	for _, await := range pending {
		obs.LogCleanup(await(budget))
	}
}

func (h *hub) incarnationOf(name string) string {
	sess, ok := h.st.FindSession(name)
	if !ok {
		return ""
	}
	return sess.Incarnation
}

func (h *hub) stoppingBridge(name string) <-chan struct{} {
	if h.stopping == nil {
		return nil
	}
	return h.stopping(name)
}

func (h *hub) relaunchWhenSettled(ctx context.Context, name string, settled <-chan struct{}) {
	if _, pending := h.relaunching[name]; pending {
		return
	}
	if h.relaunching == nil {
		h.relaunching = make(map[string]struct{})
	}
	h.relaunching[name] = struct{}{}
	end := h.relaunches.Begin()
	go func() {
		defer end()
		select {
		case <-settled:
		case <-h.relaunchStop:
			return
		}
		h.relaunchSettled(ctx, name)
	}()
}

func (h *hub) relaunchSettled(ctx context.Context, name string) {
	batch, err := h.relaunchLocked(ctx, name)
	batch.await(h)
	obs.LogCleanup(err)
}

func (h *hub) relaunchLocked(ctx context.Context, name string) (retiredBatch, error) {
	h.lifecycle.Lock()
	defer h.releaseLifecycle()
	batch := h.newBatch()
	delete(h.relaunching, name)
	if h.isLive(name) {
		return batch, nil
	}
	retired, err := h.reviveLocked(ctx, name, batch.window)
	batch.retired = retired
	return batch, err
}

func (h *hub) BeginClose(name string) func(error) {
	releasePushes := h.turnPushes.Hold(name)
	h.lifecycle.Lock()
	defer h.lifecycle.Unlock()
	h.closes.begin(name, h.incarnationOf(name))
	driver := h.closingDriver(name)
	reopen := func() {}
	if driver != nil {
		reopen = driver.Backlog.CloseForGood()
	}
	return func(err error) {
		defer releasePushes()
		h.lifecycle.Lock()
		defer h.lifecycle.Unlock()
		h.closes.finish(name, err)
		if err != nil {
			reopen()
		}
	}
}

func (h *hub) closingDriver(name string) *live.Session {
	if h.sessions == nil {
		return nil
	}
	return h.sessions.Lookup(name)
}

func (h *hub) reviveLocked(ctx context.Context, name string, window inflight.Window) ([]retirement, error) {
	sess, ok := h.st.FindSession(name)
	if _, closing := h.closes.of(sess); !ok || sess.Archived || closing {
		return nil, nil
	}
	if err := h.admitWorkdir(sess); err != nil {
		h.journalStart(name, err)
		return nil, err
	}
	retired, err := h.goLiveBridgedLocked(ctx, sess, window)
	h.journalStart(name, err)
	return retired, err
}

func (h *hub) closeLifecycleLocked() {
	if h.closed {
		return
	}
	h.closed = true
	if h.relaunchStop != nil {
		close(h.relaunchStop)
	}
}

func (h *hub) startBridgeLocked(sess state.Session, wasLive bool, grace time.Duration) ([]retirement, error) {
	if h.startBridge == nil {
		return nil, nil
	}
	err := h.startBridge(sess, grace)
	if err == nil || wasLive {
		return nil, err
	}
	running, dropped := h.dropLocked(sess.Name, nil)
	if !dropped {
		return nil, err
	}
	return []retirement{{name: sess.Name, live: running}}, err
}

func (h *hub) isLive(name string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.live[name]
	return ok
}

func (h *hub) goLiveLocked(ctx context.Context, sess state.Session) error {
	if h.runtime.Dir() == "" {
		return errNoRuntimeLayout
	}
	if h.closed {
		return errHubClosed
	}
	if h.isLive(sess.Name) {
		return nil
	}
	if h.stoppingBridge(sess.Name) != nil {
		return supervisor.ErrStillStopping
	}
	controlPath := control.SocketPath(h.runtime, h.instanceID, sess.Name)
	if err := h.runtime.Check(controlPath); err != nil {
		return err
	}
	listener, err := h.listen(context.WithoutCancel(ctx), controlPath)
	if err != nil {
		return h.messages.CausedFailure(i18n.English, err, clitext.SessionGoLive, map[string]any{clitext.ParamName: sess.Name})
	}
	acc := control.Serve(context.WithoutCancel(ctx), listener)
	h.noteListened(sess.Name)
	sctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	commands, err := daemonsocket.Listen(sctx, h.runtime, daemonlink.SessionCommandPath(h.runtime, h.instanceID, sess.Name))
	if err != nil {
		cancel()
		obs.LogCleanup(acc.Close())
		return h.messages.CausedFailure(i18n.English, err, clitext.SessionGoLive, map[string]any{clitext.ParamName: sess.Name})
	}
	bound := boundGateways(h.gws, sess.BoundGateways())
	terms := liveModelTerms(h.st, h.models, sess.Name)
	h.trail.Announce(sess.Name, sessionstore.MarksOf(sess))
	done := make(chan struct{})
	h.trackStartup(startupRun{name: sess.Name, cancel: cancel, done: done})
	go func() {
		defer h.untrackStartup(done)
		defer close(done)
		runSession(sctx, h.sessions, acc, h.asked, driverNeeds{
			name:        sess.Name,
			incarnation: sess.Incarnation,
			agent:       sess.Agent,
			channel:     sess.ChannelID,
			following:   audience.Following{Gateways: bound, Levels: sess.NotifyLevels, Salons: sess.Salons},
			warnings:    h.warnings,
			language:    liveSessionLanguage(h.st, sess.Name),
			operator:    h.textLanguage(),
			publish:     h.shellTap(sess.Name, sess.Incarnation),
			gate:        h.budgetGate(),
			terms:       terms,
			sink:        h.liveSink(sess),
			metrics:     h.metrics,
		})
		if err := acc.Err(); err != nil {
			h.acceptFailed(sess.Name, done, err)
		}
	}()

	server := h.sessionServer(sess.Name)
	serving := server.Serve(sctx, commands)
	releaseSockets := sync.OnceFunc(func() {
		releaseCommandSockets(acc, commands, cancel, serving.Stopped)
	})
	h.mu.Lock()
	h.live[sess.Name] = liveSession{incarnation: sess.Incarnation, cancel: cancel, done: done, released: serving.Released, release: releaseSockets, gateways: sess.BoundGateways()}
	h.mu.Unlock()
	return nil
}

func releaseCommandSockets(acc, commands io.Closer, cancel context.CancelFunc, stopped <-chan struct{}) {
	obs.LogCleanup(acc.Close())
	obs.LogCleanup(commands.Close())
	cancel()
	<-stopped
}

type startupRun struct {
	name   string
	cancel context.CancelFunc
	done   chan struct{}
}

func (h *hub) trackStartup(run startupRun) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.startups == nil {
		h.startups = make(map[<-chan struct{}]startupRun)
	}
	h.startups[run.done] = run
}

func (h *hub) untrackStartup(done <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.startups, done)
}

func (h *hub) startupsLocked() []startupRun {
	return slices.Collect(maps.Values(h.startups))
}

func (h *hub) stopStartups(starts []startupRun) {
	window, cancel := h.newGrace()
	defer cancel()
	for _, start := range starts {
		start.cancel()
	}
	for _, start := range starts {
		if !window.Finished(start.done) {
			h.warnSessionOverrun(start.name)
			return
		}
	}
}

func (h *hub) stopLive() {
	h.lifecycle.Lock()
	h.closeLifecycleLocked()
	h.mu.Lock()
	lives := make(map[string]liveSession, len(h.live))
	maps.Copy(lives, h.live)
	starts := h.startupsLocked()
	h.mu.Unlock()
	h.lifecycle.Unlock()
	for _, running := range lives {
		running.cancel()
		running.release()
	}
	window, cancel := h.newGrace()
	for name, running := range lives {
		h.awaitTeardown(name, running, window)
	}
	cancel()
	h.awaitInFlight()
	h.stopStartups(starts)
	h.sessions.persists.Await(h.warnPersistOverrun)
}

func (h *hub) noteListened(session string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.listenedSessions == nil {
		h.listenedSessions = make(map[string]struct{})
	}
	h.listenedSessions[session] = struct{}{}
}

func (h *hub) closeAndRemoveSockets() error {
	h.lifecycle.Lock()
	h.closeLifecycleLocked()
	h.mu.Lock()
	sessions := slices.Collect(maps.Keys(h.listenedSessions))
	starts := h.startupsLocked()
	h.mu.Unlock()
	h.lifecycle.Unlock()
	h.awaitInFlight()
	h.stopStartups(starts)
	h.sessions.persists.Await(h.warnPersistOverrun)
	h.sessions.persists.Stop()
	h.closeWarnings()
	return daemonsocket.RemoveFiles(h.socketPaths(sessions)...)
}

func (h *hub) socketPaths(sessions []string) []string {
	paths := []string{daemonlink.CommandPath(h.runtime, h.instanceID), daemonlink.EventsPath(h.runtime, h.instanceID)}
	for _, session := range sessions {
		paths = append(paths, daemonlink.SessionCommandPath(h.runtime, h.instanceID, session), control.SocketPath(h.runtime, h.instanceID, session))
	}
	return paths
}

func (h *hub) closeWarnings() {
	window, cancel := h.newGrace()
	defer cancel()
	h.flushWarningsWithin(window)
	h.sink.Close()
}

func (h *hub) goDead(name string) {
	h.lifecycle.Lock()
	batch := h.newBatch()
	batch.retired = h.goDeadLocked(name, batch.window)
	h.releaseLifecycle()
	batch.await(h)
}

func (h *hub) goDeadLocked(name string, window inflight.Window) []retirement {
	running, dropped := h.dropLocked(name, nil)
	halted := h.haltBridgeWithin(name, window)
	h.forget(name)
	if !dropped {
		return nil
	}
	return []retirement{{name: name, live: running, haltOverran: !halted}}
}

func (h *hub) haltBridge(name string) {
	if h.stopBridge != nil {
		obs.LogCleanup(h.stopBridge(name))
	}
}

func (h *hub) acceptFailed(name string, done <-chan struct{}, cause error) {
	end, retired := h.retireFailed(name, done)
	if !retired {
		return
	}
	defer end()
	h.forget(name)
	warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(name), cause, clitext.WarnSessionAcceptFailed, map[string]any{clitext.ParamName: name})
}

func (h *hub) retireFailed(name string, done <-chan struct{}) (func(), bool) {
	h.lifecycle.Lock()
	defer h.releaseLifecycle()
	if h.closed {
		return nil, false
	}
	if _, ok := h.dropLocked(name, done); !ok {
		return nil, false
	}
	end := h.acceptFails.Begin()
	h.haltBridgeWithinGrace(name)
	return end, true
}

func (h *hub) haltBridgeWithinGrace(name string) {
	window, cancel := h.newGrace()
	defer cancel()
	h.haltBridgeWithin(name, window)
}

func (h *hub) haltBridgeWithin(name string, window inflight.Window) bool {
	if h.stopBridge == nil {
		return true
	}
	return h.withinGrace(name, window, func() { h.haltBridge(name) })
}

func (h *hub) withinGrace(name string, window inflight.Window, step func()) bool {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		step()
	}()
	if window.Finished(finished) {
		return true
	}
	h.warnSessionOverrun(name)
	return false
}

func (h *hub) warnSessionOverrun(name string) {
	text := h.messages.For(h.sessionLanguageSource(name)()).Text(clitext.WarnSessionTeardownOverrun, h.overrunParams(name))
	obs.LogCleanup(h.sink.Announce(text))
}

func (h *hub) overrunParams(name string) map[string]any {
	return map[string]any{clitext.ParamName: name, clitext.ParamGrace: h.teardownGrace.String()}
}

func (h *hub) dropLocked(name string, only <-chan struct{}) (liveSession, bool) {
	h.mu.Lock()
	running, ok := h.live[name]
	if ok && only != nil && running.done != only {
		ok = false
	}
	if ok {
		delete(h.live, name)
	}
	h.mu.Unlock()
	if ok {
		running.cancel()
		running.release()
	}
	return running, ok
}

func (h *hub) forget(name string) {
	if h.coordinator != nil {
		h.coordinator.Forget(name)
	}
}

func (h *hub) awaitTeardown(name string, running liveSession, window inflight.Window) {
	for _, finished := range []<-chan struct{}{running.done, running.released} {
		if finished == nil {
			continue
		}
		if !window.Finished(finished) {
			h.warnSessionOverrun(name)
			return
		}
	}
}
