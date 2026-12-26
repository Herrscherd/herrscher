package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbMove         = "move"
	paramMoveHost    = "host"
	paramMoveWait    = "wait"
	paramMoveCheck   = "check"
	moveRestartGrace = 5 * time.Second
	moveWaitPoll     = 200 * time.Millisecond
	moveWaitLimit    = 30 * time.Minute
	moveRunLimit     = 30 * time.Minute
)

var (
	errMoveNoName         = localized.NewSentinel(clitext.HostFaultMoveNoName, "name the session to move with --name")
	errMoveNoHost         = localized.NewSentinel(clitext.HostFaultMoveNoHost, "name the host to move the session to with --host")
	errMoveSameHost       = localized.NewSentinel(clitext.HostFaultMoveSameHost, "the session already runs on that host: name another host to move it")
	errMoveBusy           = localized.NewSentinel(clitext.HostFaultMoveBusy, "the session is in a turn or has messages waiting: move it between two turns")
	errMoveFailed         = localized.NewSentinel(clitext.HostFaultMoveFailed, "the session move stopped and the session stays on its origin host")
	errMoveScratch        = localized.NewSentinel(clitext.HostFaultMoveScratch, "a scratch session has no worktree to move")
	errMoveRunDir         = localized.NewSentinel(clitext.HostFaultMoveRunDir, "the session runs in a subdirectory of its worktree: that layout cannot move yet")
	errMoveNotGit         = localized.NewSentinel(clitext.HostFaultMoveNotGit, "the destination project is not a git repository: nothing to carry the session into")
	errMoveHandoffRefused = localized.NewSentinel(clitext.HostFaultMoveHandoffRefused, "the destination did not take the conversation handoff")
	errMoveStopping       = localized.NewSentinel(clitext.HostFaultMoveStopping, "the daemon is stopping: ask for the move again once it is back")
	errMovePending        = localized.NewSentinel(clitext.HostFaultMovePending, "a move of this session already waits for the end of its turn: wait for it to run before asking again")
)

type moveTarget struct {
	origin      sessionmove.Origin
	destination sessionmove.Target
	worktree    string
}

type moveWaitPolicy struct {
	poll  time.Duration
	limit time.Duration
}

type moveDeps struct {
	messages *clitext.Messages

	lang     languageSource
	store    *state.State
	wait     moveWaitPolicy
	reserve  func(ctx context.Context, host string) (*state.HostSlot, error)
	claim    func(session string) (func(), bool)
	sides    func(ctx context.Context, sess state.Session, destination string) (moveTarget, error)
	setMoved func(name, host, worktree, token string) error
	restart  func(sess state.Session) error
	handoff  func(ctx context.Context, name string) bool
	seed     func(name, task string) bool
	refuse   func(name, task string)
	runs     *moveRuns
	spawn    func(run func(ctx context.Context)) bool
}

type moveServices struct {
	messages *clitext.Messages
	reserve  func(ctx context.Context, host string) (*state.HostSlot, error)
	sides    func(ctx context.Context, sess state.Session, destination string) (moveTarget, error)
	claim    func(session string) (func(), bool)
	restart  func(sess state.Session) error
	handoff  func(ctx context.Context, name string) bool
	seed     func(name, task string) bool
	refuse   func(name, task string)
}

type moveRuns struct {
	begin   func() (context.Context, context.CancelFunc)
	mu      sync.Mutex
	pending map[string]bool
	closed  bool
	running sync.WaitGroup
}

func newMoveRuns(lifetime context.Context) *moveRuns {
	return &moveRuns{
		begin: func() (context.Context, context.CancelFunc) {
			return context.WithCancel(lifetime)
		},
		pending: make(map[string]bool),
	}
}

func (r *moveRuns) claimDeferred(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pending[name] {
		return false
	}
	r.pending[name] = true
	return true
}

func (r *moveRuns) releaseDeferred(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.pending, name)
}

func (r *moveRuns) start(run func(ctx context.Context)) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	r.running.Go(func() {
		ctx, cancel := r.begin()
		defer cancel()
		run(ctx)
	})
	return true
}

func (r *moveRuns) stopped() <-chan struct{} {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.running.Wait()
	}()
	return done
}

func newMoveDeps(messages *clitext.Messages, lang languageSource, store *state.State, runs *moveRuns, services moveServices) moveDeps {
	return moveDeps{
		messages: messages,
		lang:     lang,
		store:    store,
		wait:     moveWaitPolicy{poll: moveWaitPoll, limit: moveWaitLimit},
		reserve:  services.reserve,
		claim:    services.claim,
		sides:    services.sides,
		setMoved: store.SetMovedSession,
		restart:  services.restart,
		handoff:  services.handoff,
		seed:     services.seed,
		refuse:   services.refuse,
		runs:     runs,
		spawn:    runs.start,
	}
}

func (p hostPlacer) reserveMoveSlot(ctx context.Context, host string) (*state.HostSlot, error) {
	if host == "" {
		return state.NoHostSlot(), nil
	}
	return p.takeSlot(func(reserve fleet.Reserve) error { return p.placement.Admit(ctx, host, reserve) })
}

func (p hostPlacer) moveSidesFor(_ context.Context, sess state.Session, destination string) (moveTarget, error) {
	return p.moveTargetFor(sess, destination)
}

func sessionMoveCmd(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State, placer hostPlacer, sessions *sessionTable, sup supervisorRestarter, partDir string, runs *moveRuns) contracts.LeafNode {
	return sessionMoveVerb(name, newMoveDeps(messages, lang, store, runs, moveServices{
		messages: placer.messages,
		reserve:  placer.reserveMoveSlot,
		sides:    placer.moveSidesFor,
		claim:    sessions.claimIdle,
		restart: func(sess state.Session) error {
			return sup.RestartWithin(sess, moveRestartGrace)
		},
		handoff: func(ctx context.Context, name string) bool {
			return manager.DeliverHandoff(ctx, store.Log(), sessions.attemptSeeder(), sessions.refuser(), state.TranscriptPath(partDir, name), name)
		},
		seed:   sessions.attemptSeeder(),
		refuse: sessions.refuser(),
	}))
}

type supervisorRestarter interface {
	RestartWithin(sess state.Session, grace time.Duration) error
}

func sessionMoveVerb(name func(string) contracts.Name, deps moveDeps) contracts.LeafNode {
	return contracts.Leaf(name(verbMove), contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		if input.Bool(paramMoveCheck) {
			return deps.check(ctx, input)
		}
		return cli.Data(deps.run(ctx, input))
	}).Bound(moveWaitLimit+moveRunLimit).Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).Access(authz.SessionResource).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionMoveName, true).Param(paramMoveHost, clitext.CmdParamSessionMoveHost, true).Param(paramMoveWait, clitext.CmdParamSessionMoveWait, false).Param(paramMoveCheck, clitext.CmdParamSessionMoveCheck, false)
}

func moveRequest(input contracts.Input) (name, destination string, err error) {
	name = strings.TrimSpace(input.Get(paramName))
	if name == "" {
		return "", "", errMoveNoName
	}
	destination = strings.TrimSpace(input.Get(paramMoveHost))
	if destination == "" {
		return "", "", errMoveNoHost
	}
	if destination == fleet.Local {
		destination = ""
	}
	return name, destination, nil
}

func (d moveDeps) run(ctx context.Context, input contracts.Input) (string, error) {
	name, destination, err := moveRequest(input)
	if err != nil {
		return "", err
	}
	if _, err := d.admit(ctx, name, destination); err != nil {
		return "", err
	}
	if authz.PrincipalFrom(ctx).Session == name {
		if !d.runs.claimDeferred(name) {
			return "", errMovePending
		}
		if !d.spawn(d.deferred(name, destination)) {
			d.runs.releaseDeferred(name)
			return "", errMoveStopping
		}
		return d.deferredReply(name, destination), nil
	}
	return d.execute(ctx, name, destination, input.Bool(paramMoveWait))
}

func (d moveDeps) admit(ctx context.Context, name, destination string) (state.Session, error) {
	sess, ok := d.store.FindSession(name)
	if !ok {
		return state.Session{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	if err := d.checkWriter(ctx, sess); err != nil {
		return state.Session{}, err
	}
	if sess.Host == destination {
		return state.Session{}, errMoveSameHost
	}
	if err := d.checkDestination(destination, sess); err != nil {
		return state.Session{}, err
	}
	return sess, nil
}

type moveCheckView struct {
	Session  string `json:"session"`
	Host     string `json:"host"`
	Possible bool   `json:"possible"`
	Reason   string `json:"reason,omitempty"`
}

func (d moveDeps) check(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, destination, err := moveRequest(input)
	if err != nil {
		return contracts.Result{}, err
	}
	view := moveCheckView{Session: name, Host: hostLabel(destination), Possible: true}
	refusal := d.probe(ctx, name, destination)
	if refusal != nil {
		view.Possible = false
		view.Reason = moveReasonKey(refusal)
	}
	return cli.Rendered(view, func(messages *clitext.Messages, lang i18n.Language) (string, error) {
		if refusal == nil {
			return messages.For(lang).Text(clitext.SessionMoveCheckPossible, clitext.Params{
				clitext.ParamName: name,
				clitext.ParamHost: view.Host,
			}), nil
		}
		return LocalizeError(messages, lang, refusal).Error(), nil
	}), nil
}

func (d moveDeps) probe(ctx context.Context, name, destination string) error {
	sess, err := d.admit(ctx, name, destination)
	if err != nil {
		return err
	}
	release, idle := d.claim(name)
	if !idle {
		return errMoveBusy
	}
	release()
	slot, err := d.reserve(ctx, destination)
	if err != nil {
		return err
	}
	slot.Release()
	_, err = d.sides(ctx, sess, destination)
	return err
}

func moveReasonKey(err error) string {
	var keyed interface{ Key() localized.Key }
	if errors.As(err, &keyed) {
		return string(keyed.Key())
	}
	return ""
}

func (d moveDeps) checkWriter(ctx context.Context, sess state.Session) error {
	actor, err := d.store.ActorOfPrincipal(authz.PrincipalFrom(ctx).ID)
	if err != nil {
		return err
	}
	return projectRoleFault(d.store.RequireSessionProjectRole(sess.Name, actor, projects.RoleWrite))
}

func projectRoleFault(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, projects.ErrRole), errors.Is(err, projects.ErrNotMember):
		return fmt.Errorf("%w: %w", errProjectRoleTooLow, err)
	}
	return err
}

func (d moveDeps) checkDestination(destination string, sess state.Session) error {
	if _, err := d.store.SessionProjectHost(sess.Name, destinationHostName(destination)); err != nil {
		return projectHostFault(err)
	}
	if destination == "" {
		return nil
	}
	host, ok := d.store.FindHost(destination)
	if !ok {
		return fleet.NotRegistered(d.store.SnapshotHosts(), destination)
	}
	return host.CheckProject(sess.Project)
}

func destinationHostName(destination string) string {
	if destination == "" {
		return fleet.Local
	}
	return destination
}

func projectHostFault(err error) error {
	if errors.Is(err, projects.ErrHostUnknown) {
		return fmt.Errorf("%w: %w", errProjectHostDenied, err)
	}
	return err
}

func (d moveDeps) execute(ctx context.Context, name, destination string, wait bool) (string, error) {
	release, err := d.claimTurn(ctx, name, wait)
	if err != nil {
		return "", err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, moveRunLimit)
	defer cancel()
	sess, err := d.checkAtExecution(name, destination)
	if err != nil {
		return "", err
	}
	slot, err := d.reserve(ctx, destination)
	if err != nil {
		return "", err
	}
	defer slot.Release()
	target, err := d.sides(ctx, sess, destination)
	if err != nil {
		return "", err
	}
	resume := declaration.Resumable(sess.Vendor) && sess.ResumeToken != ""
	outcome, err := sessionmove.Run(ctx, sessionmove.Plan{
		Origin:      target.origin,
		Destination: target.destination,
		Token:       sess.ResumeToken,
		Resume:      resume,
		Commit:      d.commit(sess, destination, target.worktree, resume),
	})
	if err != nil {
		return "", moveFailure(err)
	}
	return d.reply(name, destination, outcome, sess), nil
}

func (d moveDeps) checkAtExecution(name, destination string) (state.Session, error) {
	sess, found := d.store.FindSession(name)
	if !found {
		return state.Session{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	if sess.Host == destination {
		return state.Session{}, errMoveSameHost
	}
	return sess, d.checkDestination(destination, sess)
}

func (d moveDeps) deferred(name, destination string) func(ctx context.Context) {
	return func(ctx context.Context) {
		defer d.runs.releaseDeferred(name)
		if _, err := d.execute(ctx, name, destination, true); err != nil {
			d.reportDeferred(ctx, name, destination, err)
		}
	}
}

func (d moveDeps) reportDeferred(ctx context.Context, name, destination string, err error) {
	host := hostLabel(destination)
	lang := namedSessionLanguage(d.store, name, d.lang())
	d.store.Log().Warn("session move deferred to the end of its turn failed", "session", name, "host", host, "err", err)
	reason := LocalizeError(d.messages, lang, err).Error()
	notice := d.messages.For(lang).Text(clitext.SessionMoveDeferredFailed, clitext.Params{
		clitext.ParamName: name,
		clitext.ParamHost: host,
	}) + d.messages.CauseDetail(i18n.Resolve(lang), localized.CauseError(reason))
	if !manager.DeliverSeed(ctx, d.seed, d.refuse, name, notice) {
		d.store.Log().Warn("session move notice not delivered", "session", name)
	}
}

func (d moveDeps) deferredReply(name, destination string) string {
	lang := namedSessionLanguage(d.store, name, d.lang())
	return d.messages.For(lang).Text(clitext.SessionMoveDeferred, clitext.Params{
		clitext.ParamName: name,
		clitext.ParamHost: hostLabel(destination),
	})
}

func hostLabel(destination string) string {
	if destination == "" {
		return fleet.Local
	}
	return destination
}

func (d moveDeps) claimTurn(ctx context.Context, name string, wait bool) (func(), error) {
	release, idle := d.claim(name)
	if idle {
		return release, nil
	}
	if !wait {
		return nil, errMoveBusy
	}
	limit := time.NewTimer(d.wait.limit)
	defer limit.Stop()
	ticker := time.NewTicker(d.wait.poll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-limit.C:
			return nil, errMoveBusy
		case <-ticker.C:
		}
		if release, idle := d.claim(name); idle {
			return release, nil
		}
	}
}

func (d moveDeps) commit(sess state.Session, destination, worktree string, resume bool) func(context.Context) error {
	token := sess.ResumeToken
	if !resume {
		token = ""
	}
	return func(ctx context.Context) error {
		if err := d.setMoved(sess.Name, destination, worktree, token); err != nil {
			return err
		}
		restartErr := d.startMoved(ctx, sess.Name, resume)
		if restartErr == nil {
			return nil
		}
		if revertErr := d.setMoved(sess.Name, sess.Host, sess.Worktree, sess.ResumeToken); revertErr != nil {
			return &moveStateError{cause: errors.Join(restartErr, revertErr)}
		}
		return errors.Join(restartErr, d.restart(sess))
	}
}

func (d moveDeps) startMoved(ctx context.Context, name string, resume bool) error {
	moved, found := d.store.FindSession(name)
	if !found {
		return &NotFoundError{Kind: kindSession, Name: name}
	}
	if err := d.restart(moved); err != nil {
		return err
	}
	if !resume && !d.handoff(ctx, name) {
		return errMoveHandoffRefused
	}
	return nil
}

type moveStateError struct {
	cause error
}

func (e *moveStateError) Error() string {
	return e.render(clitext.NewMessages(), i18n.English, englishText)
}

func (e *moveStateError) render(messages *clitext.Messages, lang i18n.Language, localize func(error) string) string {
	return moveText(messages, lang, clitext.HostFaultMoveStateAtDest, nil) + messages.CauseDetail(lang, localized.CauseError(localize(e.cause)))
}

func (e *moveStateError) Unwrap() []error {
	return []error{sessionmove.ErrStateAtDestination, e.cause}
}

type moveDestinationDirError struct {
	path string
	want string
}

func (e *moveDestinationDirError) Error() string {
	return e.render(clitext.NewMessages(), i18n.English)
}

func (e *moveDestinationDirError) render(messages *clitext.Messages, lang i18n.Language) string {
	return moveText(messages, lang, clitext.HostFaultMoveDestinationDir, clitext.Params{
		clitext.ParamPath: e.path,
		clitext.ParamWant: e.want,
	})
}

type moveStoppedError struct {
	stage *sessionmove.StageError
}

func (e *moveStoppedError) Error() string {
	return e.render(clitext.NewMessages(), i18n.English, englishText)
}

func (e *moveStoppedError) render(messages *clitext.Messages, lang i18n.Language, localize func(error) string) string {
	text := moveText(messages, lang, clitext.HostFaultMoveStopped, clitext.Params{
		clitext.ParamStage: moveStageText(messages, lang, e.stage.Stage),
	}) + messages.CauseDetail(lang, localized.CauseError(localize(e.stage.Err)))
	if e.stage.Partial() {
		text += " " + moveText(messages, lang, clitext.HostFaultMovePartial, nil) + messages.CauseDetail(lang, localized.CauseError(localize(e.stage.Cleanup)))
	}
	return text
}

func moveStageKey(stage sessionmove.Stage) (clitext.Key, bool) {
	switch stage {
	case sessionmove.StageTranscript:
		return clitext.HostFaultMoveStageTranscript, true
	case sessionmove.StagePrepare:
		return clitext.HostFaultMoveStagePrepare, true
	case sessionmove.StageCapture:
		return clitext.HostFaultMoveStageCapture, true
	case sessionmove.StageReceive:
		return clitext.HostFaultMoveStageReceive, true
	case sessionmove.StageApply:
		return clitext.HostFaultMoveStageApply, true
	case sessionmove.StageDeposit:
		return clitext.HostFaultMoveStageDeposit, true
	case sessionmove.StageCommit:
		return clitext.HostFaultMoveStageCommit, true
	}
	return "", false
}

func moveStageText(messages *clitext.Messages, lang i18n.Language, stage sessionmove.Stage) string {
	key, known := moveStageKey(stage)
	if !known {
		return string(stage)
	}
	return moveText(messages, lang, key, nil)
}

func moveText(messages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params) string {
	text, err := messages.Text(lang, key, params)
	if err != nil {
		return err.Error()
	}
	return text
}

func englishText(err error) string {
	return err.Error()
}

func localizedMoveError(messages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	localize := func(cause error) string {
		return LocalizeError(messages, lang, cause).Error()
	}
	if stopped, found := errors.AsType[*moveStoppedError](err); found {
		return stopped.render(messages, lang, localize), true
	}
	if stateErr, found := errors.AsType[*moveStateError](err); found {
		return stateErr.render(messages, lang, localize), true
	}
	if dirErr, found := errors.AsType[*moveDestinationDirError](err); found {
		return dirErr.render(messages, lang), true
	}
	return "", false
}

func (e *moveStoppedError) Unwrap() []error {
	return []error{errMoveFailed, e.stage}
}

func moveFailure(err error) error {
	var stage *sessionmove.StageError
	if !errors.As(err, &stage) {
		return err
	}
	return &moveStoppedError{stage: stage}
}

func (p hostPlacer) moveTargetFor(sess state.Session, destination string) (moveTarget, error) {
	if sess.Worktree == "" {
		return moveTarget{}, errMoveScratch
	}
	if sess.Dir != "" && sess.Dir != sess.Worktree {
		return moveTarget{}, errMoveRunDir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return moveTarget{}, err
	}
	side := moveSide{project: sess.RepoName(), name: sess.Name, dir: sess.Worktree, home: home, backend: sess.Vendor}
	origin, err := p.moveEndAt(sess.Host, side)
	if err != nil {
		return moveTarget{}, err
	}
	destinationDir, err := p.sessionDirOn(destination, sess.RepoName(), sess.Name)
	if err != nil {
		return moveTarget{}, err
	}
	side.dir, side.create = destinationDir, true
	target, err := p.moveEndAt(destination, side)
	if err != nil {
		return moveTarget{}, err
	}
	return moveTarget{origin: origin, destination: target, worktree: destinationDir}, nil
}

type moveEnd interface {
	sessionmove.Origin
	sessionmove.Target
}

type moveSide struct {
	project string
	name    string
	dir     string
	home    string
	backend string
	create  bool
}

func (p hostPlacer) moveEndAt(hostName string, side moveSide) (moveEnd, error) {
	if hostName == "" {
		return p.localMoveEnd(side), nil
	}
	host, transport, err := p.placement.Reach(hostName)
	if err != nil {
		return nil, err
	}
	remote := p.newRemote(transport, host.Bin)
	repo := projects.RepoDirectory(host.Workspace, side.project)
	end := sessionmove.RemoteWorktree{
		Run:      transport,
		Bin:      host.Bin,
		Repo:     repo,
		Instance: p.local.InstanceID(),
		Dir:      side.dir,
		Backend:  side.backend,
		Remove: func(ctx context.Context) error {
			return remote.RemoveAt(ctx, repo, side.dir, true)
		},
	}
	if side.create {
		end.Create = func(ctx context.Context) error {
			return createAt(ctx, side.dir, func(ctx context.Context) (string, error) {
				return remote.Create(ctx, repo, side.name, "")
			})
		}
	}
	return end, nil
}

func (p hostPlacer) localMoveEnd(side moveSide) sessionmove.LocalWorktree {
	repo := projects.RepoDirectory(p.st.WorkspaceRoot(), side.project)
	end := sessionmove.LocalWorktree{
		Dir:     side.dir,
		Home:    side.home,
		Backend: side.backend,
		Remove: func(ctx context.Context, path string) error {
			return p.local.RemoveAt(ctx, repo, path, true)
		},
	}
	if side.create {
		end.Create = func(ctx context.Context) error {
			return createAt(ctx, side.dir, func(ctx context.Context) (string, error) {
				return p.local.Create(ctx, repo, side.name, "")
			})
		}
	}
	return end
}

func (p hostPlacer) sessionDirOn(hostName, project, name string) (string, error) {
	if hostName == "" {
		return p.local.Path(projects.RepoDirectory(p.st.WorkspaceRoot(), project), name), nil
	}
	host, remote, err := p.remoteOn(hostName)
	if err != nil {
		return "", err
	}
	return remote.Path(projects.RepoDirectory(host.Workspace, project), name), nil
}

func createAt(ctx context.Context, want string, create func(context.Context) (string, error)) error {
	path, err := create(ctx)
	if err != nil {
		return err
	}
	if path == "" {
		return errMoveNotGit
	}
	if path != want {
		return &moveDestinationDirError{path: path, want: want}
	}
	return nil
}

func (d moveDeps) reply(name, destination string, outcome sessionmove.Outcome, sess state.Session) string {
	lang := namedSessionLanguage(d.store, sess.Name, d.lang())
	text := d.messages.For(lang)
	host := hostLabel(destination)
	var key clitext.Key = clitext.SessionMoved
	if !outcome.Resumed {
		key = clitext.SessionMovedNoResume
	}
	out := text.Text(key, clitext.Params{clitext.ParamName: name, clitext.ParamHost: host})
	if outcome.OriginLeft != nil {
		out += "\n" + text.Text(clitext.SessionMoveOriginLeft, clitext.Params{clitext.ParamName: name}) + d.messages.CauseDetail(i18n.Resolve(lang), outcome.OriginLeft)
	}
	return out
}
