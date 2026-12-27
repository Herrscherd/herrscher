package host

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/ctxlock"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/eventsocket"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/core/usage"
)

const defaultTeardownGrace = service.StopTeardownGrace

type resumedHosts interface {
	CheckProject(host, project string) error
	Ready(ctx context.Context, host string) (*state.HostSlot, error)
}

type hub struct {
	turnPushes  *sessiongit.TurnPushes
	forges      *hosted.Families
	lang        i18n.Language
	language    languageSource
	st          *state.State
	sup         *supervisor.Supervisor
	gws         []Deps
	connectors  *connectorcmd.Mounted
	writes      config.PluginWrites
	partDir     string
	reg         *cli.Registry
	metrics     *metrics.Registry
	deviceSpans commandExporter
	now         func() time.Time
	warnings    io.Writer
	messages    *clitext.Messages
	log         *slog.Logger

	sink        *warnsink.Sink
	hosts       resumedHosts
	stopped     <-chan struct{}
	resumeClaim func(state.Session) (func(), error)

	coordinator    *coordination.Coordinator
	eventPublisher func(session string, event contracts.Event)
	eventSocket    *eventsocket.Socket
	shells         openShells

	budget *budget.Budget

	voices *agent.Directory
	agents *agent.Store

	instanceID string
	runtime    runtimedir.Layout

	dispatchMu ctxlock.Mutex
	lifecycle  sync.Mutex
	mu         sync.Mutex
	live       map[string]liveSession
	startups   map[<-chan struct{}]startupRun

	listenedSessions map[string]struct{}
	closed           bool
	deferred         []warnsink.Await

	teardownGrace    time.Duration
	warnBudget       time.Duration
	hubOverrunWarned atomic.Bool
	listen           func(ctx context.Context, path string) (net.Listener, error)
	startBridge      func(sess state.Session, grace time.Duration) error
	stopBridge       func(name string) error
	restartBridge    func(sess state.Session, grace time.Duration) error
	stopping         func(name string) <-chan struct{}
	refused          map[string]string
	closes           closeMarks
	relaunching      map[string]struct{}
	relaunchStop     chan struct{}
	relaunches       inflight.Group
	acceptFails      inflight.Group
	persists         *inflight.Writes
	checkpoints      checkpointTaker
	seedBackend      func(context.Context, state.Session) (contracts.Backend, error)
	models           *modelcatalog.Discovery

	approvals    *approvaldesk.Desk
	accessAsked  func(questionID string) bool
	sessions     *sessionTable
	infos        *sessionview.Infos
	asked        *consent.Broker
	selfRestarts *admission.Restarts
}

type hubOption func(*hub)

func withWarnBudget(limit time.Duration) hubOption {
	return func(h *hub) { h.warnBudget = limit }
}

func withWarnings(w io.Writer) hubOption {
	return func(h *hub) { h.warnings = w }
}

func withLifetime(ctx context.Context) hubOption {
	return func(h *hub) { h.stopped = ctx.Done() }
}

func withForges(forges *hosted.Families) hubOption {
	return func(h *hub) { h.forges = forges }
}

func withAccess(access *connection.Access) hubOption {
	return func(h *hub) { h.accessAsked = access.Asked }
}

func withInfos(infos *sessionview.Infos) hubOption {
	return func(h *hub) { h.infos = infos }
}

func withResumeClaims(claim func(state.Session) (func(), error)) hubOption {
	return func(h *hub) { h.resumeClaim = claim }
}

func withModels(models *modelcatalog.Discovery) hubOption {
	return func(h *hub) { h.models = models }
}

func noResumeClaim(state.Session) (func(), error) {
	return func() {}, nil
}

func (h *hub) bindSessionState() {
	h.persists = h.sessions.persists
	h.checkpoints = newRewindDesk(h.st, h.sessions, h.models)
	if h.st != nil {
		h.st.OnSessionRenamed(func(oldName, newName string) {
			h.closes.rename(oldName, newName)
			h.shells.rename(oldName, newName)
		})
		h.st.OnSessionRemoved(h.shells.forget)
	}
}

func newHub(st *state.State, sup *supervisor.Supervisor, gws []Deps, partDir string, reg *cli.Registry, m *metrics.Registry, approvals *approvaldesk.Desk, sessions *sessionTable, writes config.PluginWrites, opts ...hubOption) *hub {
	created := &hub{log: slog.Default(), st: st, sup: sup, gws: gws, partDir: partDir, reg: reg, metrics: m, accessAsked: func(string) bool { return false }, messages: sessions.messages, live: make(map[string]liveSession), teardownGrace: defaultTeardownGrace, warnBudget: warnsink.WriteBudget, approvals: approvals, sessions: sessions, listen: control.Listen, relaunchStop: make(chan struct{}), writes: writes, resumeClaim: noResumeClaim, turnPushes: sessiongit.NewTurnPushes(sessionCheckouts{store: st}, sessionRemoteLimit, slog.Default())}
	sessions.readAdmission = created.admitTranscriptRead
	sessions.routes = created.routeMention
	for _, opt := range opts {
		opt(created)
	}
	created.bindSessionState()
	created.sink = warnsink.New(created.warnings, warnsink.Lines{Lost: created.lostWarningLine, StillRunning: created.writeStillRunningLine}, slog.Default(), created.warnBudget)
	created.warnings = created.sink
	if sup != nil {
		sup.SetFailureSink(created.reportSessionFailure)
		created.startBridge = supervisedBridge(sup.StartWithin)
		created.stopBridge = sup.Stop
		created.restartBridge = supervisedBridge(sup.RestartWithin)
		created.stopping = sup.Stopping
	}
	return created
}

func (h *hub) lostWarningLine(lost int) string {
	return h.messages.For(h.textLanguage()()).Text(clitext.WarnWarningsDropped, map[string]any{clitext.ParamCount: lost})
}

func (h *hub) writeStillRunningLine() string {
	return h.messages.For(h.textLanguage()()).Text(clitext.WarnWriteStillRunning, nil)
}

func (h *hub) operatorCommands() asOperator {
	return asOperator{disp: h, lang: h.textLanguage(), messages: h.messages}
}

func (h *hub) sessionCommands(name string) asSession {
	return asSession{disp: h, session: name, lang: h.sessionLanguageSource(name), messages: h.messages}
}

func (h *hub) sessionServer(name string) daemonsocket.Server {
	return daemonsocket.Server{Commands: h.sessionCommands(name), CancelOnHangUp: true, JoinBudget: h.teardownGrace / teardownLateShare, OnOverrun: h.warnCommandHandlerOverrun}
}

func (h *hub) reportSessionFailure(sess supervisor.Session, stage supervisor.Stage, cause error) {
	if h.eventPublisher == nil {
		slog.Warn("session failure not published, no event sink bound yet", "session", sess.Name, "stage", stage, "err", cause)
		return
	}
	if stage == supervisor.StageWorkdir {
		h.holdWorkdirGone(sess.Name)
	}
	notice, ok := h.failureNotice(sess, stage, cause)
	if !ok {
		return
	}
	h.eventPublisher(sess.Name, contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}

func sessionFailureCode(stage supervisor.Stage) contracts.Code {
	switch stage {
	case supervisor.StagePrepare:
		return contracts.CodeSessionPrepareFailed
	case supervisor.StageWorkdir:
		return contracts.CodeSessionWorkdirGone
	case supervisor.StageLaunch:
		return contracts.CodeSessionLaunchFailed
	case supervisor.StageExited:
		return contracts.CodeUnexpected
	}
	return contracts.CodeSessionLaunchFailed
}

func (h *hub) WantsJSON(args []string) bool {
	return h.reg.WantsJSON(args)
}

func (h *hub) Dispatch(ctx context.Context, args []string) (contracts.Result, error) {
	route, routed, err := h.mentionRouteOf(ctx, args)
	if err != nil {
		return contracts.Result{}, h.refusedDispatch(ctx, args, err)
	}
	if !routed {
		return h.dispatchArgs(ctx, args)
	}
	if _, err := h.dispatchArgs(ctx, route.args); err != nil {
		return contracts.Result{}, err
	}
	return h.mentionAck(ctx, route.child), nil
}

func (h *hub) dispatchArgs(ctx context.Context, args []string) (contracts.Result, error) {
	admitted, err := h.authorize(ctx, args)
	if err != nil {
		return contracts.Result{}, h.refusedDispatch(ctx, args, err)
	}
	res, runErr := h.dispatchAuthorized(authz.WithHolder(ctx, admitted.Holder), args)
	if admitted.Session != "" {
		h.announceSelfRun(admitted, runErr)
	}
	return res, h.refusedTakenName(ctx, runErr)
}

func (h *hub) announceSelfRun(admitted admission.Grant, runErr error) {
	subject := clippedSubject(admitted.Subject)
	if runErr == nil {
		h.announce(admitted.Session, selfRanNotice(admitted.Means, subject))
		return
	}
	if admitted.Restarts && h.st != nil {
		if err := h.st.ForgetRestartResume(admitted.Session); err != nil {
			slog.Warn("self restart: the resume of a failed restart was not dropped", "session", admitted.Session, "err", err)
		}
	}
	h.announce(admitted.Session, selfFailedNotice(admitted.Means, subject, runErr.Error()))
}

func selfRanNotice(means admission.Means, subject string) contracts.Notice {
	return contracts.Notice{Code: selfRanCode(means), Args: []contracts.Arg{contracts.Text(clitext.ParamSubject, subject)}}
}

func selfFailedNotice(means admission.Means, subject, detail string) contracts.Notice {
	return contracts.Notice{Code: selfFailedCode(means), Args: []contracts.Arg{contracts.Text(clitext.ParamSubject, subject), contracts.Text(clitext.ParamDetail, detail)}}
}

func selfRanCode(means admission.Means) contracts.Code {
	switch means {
	case admission.Asked:
		return contracts.CodeSelfToolsRanAsked
	case admission.Steward:
		return contracts.CodeSelfToolsRanSteward
	case admission.Direct:
	}
	return contracts.CodeSelfToolsRanDirect
}

func selfFailedCode(means admission.Means) contracts.Code {
	switch means {
	case admission.Asked:
		return contracts.CodeSelfToolsFailedAsked
	case admission.Steward:
		return contracts.CodeSelfToolsFailedSteward
	case admission.Direct:
	}
	return contracts.CodeSelfToolsFailedDirect
}

func (h *hub) dispatchAuthorized(ctx context.Context, args []string) (contracts.Result, error) {
	ctx = withOneShotSeedRuntime(ctx, h.daemonSeedRuntime)
	ctx = withLauncher(ctx, h)
	ctx = lifecycle.WithCloseGuard(withRestarter(ctx, h), h)

	if !h.reconciles(args) {
		return h.dispatchBounded(ctx, args)
	}

	return h.reconciling(ctx, h.reg.DeclaredBound(args), func(runCtx context.Context) (contracts.Result, error) {
		return h.reg.Dispatch(runCtx, args)
	})
}

func (h *hub) dispatchBounded(ctx context.Context, args []string) (contracts.Result, error) {
	runCtx, cancel := withDeclaredBound(ctx, h.reg.DeclaredBound(args))
	defer cancel()
	return h.reg.Dispatch(runCtx, args)
}

func (h *hub) reconciles(args []string) bool {
	index := h.reg.Index()
	path, _, _ := index.Resolve(args)
	facts, mounted := index.Mounted(path)
	return !mounted || facts.Reconciled
}

func (h *hub) daemonSeedRuntime() oneShotSeedRuntime {
	oneShot := h.persists.Child()
	return oneShotSeedRuntime{
		warnings:        h.warnings,
		messages:        h.messages,
		sessionLanguage: h.sessionLanguageSource,
		publish:         h.eventPublisher,
		backend:         h.seedBackend,
		models:          h.models,
		sessions:        h.sessions,
		turnWaits:       h.sessions.turnWaits,
		asked:           h.asked,
		persists:        oneShot,
		memories:        h.sessions.memories,
		recordUsage: func(ctx context.Context, sess state.Session, records []usage.Record) {
			h.recordUsageWith(ctx, oneShot, sess, records)
		},
		resume: func(session, token string) {
			h.keepResumeTokenWith(oneShot, session, token)
		},
		clearTaskDone: func(session string) {
			end := oneShot.Begin()
			defer end()
			clearTaskDoneIn(h.st)(session)
		},
		record: func(session string, entry transcripts.Entry) error {
			err := h.appendTranscriptWith(oneShot, session, entry)
			if err != nil {
				warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(session), err, clitext.WarnSessionSeedTranscript, map[string]any{clitext.ParamName: session})
			}
			return err
		},
	}
}

func (h *hub) Create(ctx context.Context, spec contracts.CreateSession) (contracts.Result, error) {
	return h.create(ctx, spec, "", "")
}

func (h *hub) CreateCoordinated(ctx context.Context, spec contracts.CreateSession, vendor, model string) (contracts.Result, error) {
	return h.create(ctx, spec, vendor, model)
}

func (h *hub) create(ctx context.Context, spec contracts.CreateSession, vendor, model string) (contracts.Result, error) {
	guest, err := h.admitCreate(ctx, spec.Name)
	if err != nil {
		return contracts.Result{}, err
	}
	if guest {
		spec, vendor, model = guestSpec(spec), "", ""
	}
	args := createArgs(spec, vendor, model)
	createPath := []string{nsSession, verbCreate}
	res, err := h.reconciling(ctx, h.reg.DeclaredBound(createPath), func(runCtx context.Context) (contracts.Result, error) {
		return h.reg.Run(runCtx, createPath, contracts.Input{Args: args})
	})
	return res, h.refusedTakenName(ctx, err)
}

func (h *hub) refusedTakenName(ctx context.Context, err error) error {
	if _, converted := errors.AsType[*cli.AccessRefusedError](err); converted {
		return err
	}
	taken, found := errors.AsType[*lifecycle.ExistsError](err)
	if !found || !admission.FromChat(ctx) {
		return err
	}
	owner := h.st.PersonOfSession(taken.Name)
	if owner != "" && owner == accessview.Of(h.st).Acting(authz.PrincipalFrom(ctx)) {
		return err
	}
	return h.chat().Hidden(ctx, taken.Name, clitext.AccessRefusalNameTaken, err)
}

func guestSpec(spec contracts.CreateSession) contracts.CreateSession {
	return contracts.CreateSession{
		Name:           spec.Name,
		ChannelID:      spec.ChannelID,
		Project:        spec.Project,
		Gateways:       spec.Gateways,
		Shared:         spec.Shared,
		Agent:          spec.Agent,
		ProjectPinned:  spec.ProjectPinned,
		CostCap:        spec.CostCap,
		TokenCap:       spec.TokenCap,
		CohortCostCap:  spec.CohortCostCap,
		CohortTokenCap: spec.CohortTokenCap,
	}
}

func createArgs(spec contracts.CreateSession, vendor, model string) map[string]string {
	args := map[string]string{paramName: spec.Name}
	setStr := func(key, value string) {
		if value != "" {
			args[key] = value
		}
	}
	setStr("channel-id", spec.ChannelID)
	setStr("project", spec.Project)
	setStr("repo", spec.Repo)
	setStr("clone", spec.Clone)
	setStr("cmd", spec.Cmd)
	setStr("backend", spec.Backend)
	setStr("vendor", vendor)
	if model == "" {
		model = spec.Model
	}
	setStr("model", model)
	setStr("host", spec.Host)
	setStr("account", spec.Account)
	setStr("effort", spec.Effort)
	setStr(paramAgent, spec.Agent)
	setStr("memory-project", spec.MemoryProject)
	setStr("memory-agent", spec.MemoryAgent)
	setStr("extractor", spec.Extractor)
	setStr("journal", spec.Journal)
	setStr("base", spec.Base)
	setStr("parent", spec.Parent)
	if len(spec.Gateways) > 0 {
		args["gateways"] = strings.Join(spec.Gateways, ",")
	}
	if spec.TerminalOnly {
		args["terminal-only"] = valueTrue
	}
	if spec.Shared {
		args["shared"] = valueTrue
	}
	if spec.ProjectPinned {
		args["project-pinned"] = valueTrue
	}
	if spec.ConsolidateEvery != 0 {
		args["consolidate-every"] = strconv.Itoa(spec.ConsolidateEvery)
	}
	return args
}

func (h *hub) Close(ctx context.Context, name string, force bool) (contracts.Result, error) {
	ctx = lifecycle.WithCloseGuard(ctx, h)
	args := map[string]string{paramName: name}
	if force {
		args["force"] = valueTrue
	}
	closePath := []string{nsSession, verbClose}
	notifyKept := h.sessions.KeptTurnsAbandonment(name)
	result, err := h.reconciling(ctx, h.reg.DeclaredBound(closePath), func(runCtx context.Context) (contracts.Result, error) {
		return h.reg.Run(runCtx, closePath, contracts.Input{Args: args})
	})
	if err == nil {
		notifyKept(ctx)
	}
	return result, err
}

func (h *hub) Sessions() []contracts.SessionInfo {
	return h.infos.All(context.Background())
}

func (h *hub) Scrollback(name string) []contracts.ScrollbackLine {
	return h.infos.Scrollback(name)
}

func (h *hub) keepResumeToken(session, token string) {
	h.keepResumeTokenWith(h.persists, session, token)
}

func (h *hub) keepResumeTokenOf(origin state.Session, token string) {
	if !h.sameRunAsStored(origin) {
		return
	}
	h.keepResumeToken(origin.Name, token)
}

func (h *hub) keepResumeTokenWith(persists *inflight.Writes, session, token string) {
	end := persists.Begin()
	defer end()
	if err := h.st.SetResumeToken(session, token); err != nil {
		warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(session), err, clitext.WarnSessionResumeToken, map[string]any{clitext.ParamName: session})
	}
}

func (h *hub) Resume(name string) error {
	sess, ok := h.st.FindSession(name)
	if !ok {
		return &roster.NotFoundError{Name: name}
	}
	if err := h.refuseClosingSession(sess); err != nil {
		return err
	}
	release, err := h.resumeClaim(sess)
	if err != nil {
		return err
	}
	defer release()
	err = h.admitWorkdir(sess)
	if err != nil {
		return err
	}
	waiting, stopWaiting := h.untilStopped()
	defer stopWaiting()
	place, err := h.resumeSlot(waiting, sess)
	if err != nil {
		return err
	}
	defer place.Release()
	resumed := sess
	resumed.Archived = false
	return h.goLiveStarted(context.Background(), resumed, func() error {
		if !sess.Archived {
			return nil
		}
		end := h.persists.Begin()
		defer end()
		return h.st.ResumeSessionInSlot(name, place)
	})
}

func (h *hub) untilStopped() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	if h.stopped == nil {
		return ctx, cancel
	}
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		select {
		case <-h.stopped:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		cancel()
		<-exited
	}
}

func (h *hub) resumeSlot(ctx context.Context, sess state.Session) (*state.HostSlot, error) {
	if !sess.Archived || sess.Host == "" || h.hosts == nil {
		return state.NoHostSlot(), nil
	}
	if err := h.hosts.CheckProject(sess.Host, sess.Project); err != nil {
		return nil, err
	}
	return h.hosts.Ready(ctx, sess.Host)
}

func (h *hub) Interrupt(name string) bool {
	return h.sessions.Interrupt(name)
}

func (h *hub) Submit(name string, inbound contracts.Inbound) bool {
	ctx, authored := asAuthor(context.Background(), inbound)
	if !authored {
		return false
	}
	reservation, err := h.admitBot(ctx, name, inbound)
	if err != nil {
		return false
	}
	return giveBackBot(reservation, h.sessions.Submit(context.WithoutCancel(ctx), name, inbound)) == nil
}

func (h *hub) Send(ctx context.Context, name string, inbound contracts.Inbound) error {
	reservation, err := h.admitBot(ctx, name, inbound)
	if err != nil {
		return err
	}
	if err := h.deliver(ctx, name, inbound); err != nil {
		return giveBackBot(reservation, err)
	}
	return nil
}

func (h *hub) deliver(ctx context.Context, name string, inbound contracts.Inbound) error {
	route, routed, err := h.routeMention(ctx, name, inbound.Text, len(inbound.Attachments) > 0)
	if err != nil {
		return err
	}
	if routed {
		inbound.Text = route.Text
		return h.sessions.SubmitRouted(ctx, name, route.Child, inbound)
	}
	if err := h.admitChat(ctx, name); err != nil {
		return err
	}
	if err := h.sessions.Submit(context.WithoutCancel(ctx), name, inbound); err != nil {
		if _, missing := errors.AsType[*live.NotRunningError](err); missing {
			return contracts.ErrNoSession
		}
		return err
	}
	return nil
}

func (h *hub) Pick(name, value string) bool {
	if connection.IsPick(value) {
		return false
	}
	handled, err := approvalview.AnswerPick(h.messages, h.approvals, name, value, true)
	if err != nil {
		slog.Debug("approval pick refused", "session", name, "err", err)
		return false
	}
	return handled || h.sessions.Pick(name, value)
}

func (h *hub) Repos(ctx context.Context) ([]contracts.RepoRef, error) {
	out := workspaceRepos(h.st.WorkspaceRoot())
	connections, err := h.forges.ForgeConnections(ctx)
	if err != nil {
		slog.Warn("repos unavailable", "err", err)
		return out, nil
	}
	for _, granted := range connections {
		repos, err := forge.New(granted.Credentials, granted.Host).List(ctx)
		if err != nil {
			slog.Warn("repos unavailable", "err", err)
			continue
		}
		out = append(out, remoteRepos(coveredRepos(granted.Folders, repos))...)
	}
	return out, nil
}

func coveredRepos(folders []string, repos []forge.Repo) []forge.Repo {
	covered := make(map[string]bool, len(folders))
	for _, folder := range folders {
		if canonical, err := connectors.CanonicalRepository(folder); err == nil {
			covered[canonical] = true
		}
	}
	var out []forge.Repo
	for _, repo := range repos {
		if canonical, err := connectors.CanonicalRepository(repo.FullName); err == nil && covered[canonical] {
			out = append(out, repo)
		}
	}
	return out
}

func remoteRepos(repos []forge.Repo) []contracts.RepoRef {
	out := make([]contracts.RepoRef, 0, len(repos))
	for _, repo := range repos {
		spec := repo.Spec()
		if spec == "" {
			continue
		}
		out = append(out, contracts.RepoRef{Name: spec, Description: repo.Desc})
	}
	return out
}

func workspaceRepos(workspace string) []contracts.RepoRef {
	if workspace == "" {
		return nil
	}
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return nil
	}
	var out []contracts.RepoRef
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(workspace, entry.Name(), ".git")); err != nil {
			continue
		}
		out = append(out, contracts.RepoRef{Name: entry.Name(), Description: "workspace checkout", Local: true})
	}
	return out
}

var (
	_ contracts.SessionControl = (*hub)(nil)
	_ contracts.AgentDirectory = (*hub)(nil)
)

func (h *hub) AgentVoices(gateway string) []contracts.AgentVoice {
	return h.voices.AgentVoices(gateway)
}

func (h *hub) eventJournal() *eventjournal.Journal {
	if h.sessions == nil || h.sessions.journal == nil {
		return eventjournal.New(time.Now())
	}
	return h.sessions.journal
}
