package host

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const (
	seedAttempts       = 50
	seedBackoff        = 100 * time.Millisecond
	maxSpawnNameProbes = 100
)

type sessionCreator interface {
	CreateCoordinated(context.Context, contracts.CreateSession, string, string) (contracts.Result, error)
}
type agentLookup interface {
	Get(name string) (agent.Agent, bool)
	List() ([]agent.Agent, error)
}
type cleanBrancher interface {
	IsCleanAt(ctx context.Context, path string) (bool, error)
	Branch(name string) string
	BranchAt(ctx context.Context, path string) (string, error)
	BranchExistsAt(ctx context.Context, path, branch string) (bool, error)
	MergeInto(ctx context.Context, leadPath, branch string) (worktree.MergeOutcome, []string, error)
}
type sessionLister interface {
	SnapshotSessions() []state.Session
}
type sessionCloser interface {
	Close(ctx context.Context, name string, force bool) (contracts.Result, error)
}

type coordinator struct {
	messages   *clitext.Messages
	creator    sessionCreator
	agents     agentLookup
	wt         cleanBrancher
	sessions   sessionLister
	closer     sessionCloser
	seed       func(session, task string, handoff backlog.Handoff) bool
	markDone   func(name string, done bool) error
	refuse     func(session, task string, handoff backlog.Handoff)
	posture    func(ctx context.Context, session, mode string) error
	workerMode func(name, vendor, mode string) error
	daemonMode func() string

	mu       sync.Mutex
	reported map[string]map[string]bool
	expected map[string]int
	gates    map[string]chan struct{}
	orphans  map[string]string
}

func newCoordinator(messages *clitext.Messages, creator sessionCreator, agents agentLookup, worktrees cleanBrancher, sessions sessionLister, closer sessionCloser, seed func(string, string, backlog.Handoff) bool) *coordinator {
	return &coordinator{
		messages: messages, creator: creator, agents: agents, wt: worktrees, sessions: sessions, closer: closer, seed: seed,
		workerMode: noWorkerModeCheck,
		reported:   make(map[string]map[string]bool),
		expected:   make(map[string]int),
		gates:      make(map[string]chan struct{}),
		orphans:    make(map[string]string),
	}
}

func noWorkerModeCheck(string, string, string) error { return nil }

func (c *coordinator) findSession(name string) (state.Session, bool) {
	return findByName(c.sessions.SnapshotSessions(), name)
}

// CoordinationView is a read-only snapshot of a session's join state, projected
// from the coordinator's in-memory maps for observability (Neublox reads it via
// session list --json). It exposes only state the coordinator actually holds.
// No invented phase: reported/expected are the join counters, complete is the
// deterministic barrier (the same done>=N Report uses).
type CoordinationView struct {
	Role     string
	Lead     string
	Reported int
	Expected int
	Complete bool
}

type coordViewAdapter struct{ c *coordinator }

func (a coordViewAdapter) CoordinationView(name string) (manager.CoordView, bool) {
	view, ok := a.c.CoordinationView(name)
	if !ok {
		return manager.CoordView{}, false
	}
	return manager.CoordView{
		Role: view.Role, Lead: view.Lead, Reported: view.Reported,
		Expected: view.Expected, Complete: view.Complete,
	}, true
}

func (c *coordinator) CoordinationView(name string) (CoordinationView, bool) {
	c.mu.Lock()
	_, hasReported := c.reported[name]
	expected, hasExpected := c.expected[name]
	reportedCount := len(c.reported[name])
	c.mu.Unlock()
	if hasReported || hasExpected {
		return CoordinationView{
			Role:     roleLead,
			Lead:     name,
			Reported: reportedCount,
			Expected: expected,
			Complete: expected > 0 && reportedCount >= expected,
		}, true
	}
	if sess, ok := c.findSession(name); ok {
		if role := agent.DelegationRole(sess.Parent); role != "" {
			return CoordinationView{Role: role, Lead: sess.Parent}, true
		}
	}
	return CoordinationView{}, false
}

func findByName(sessions []state.Session, name string) (state.Session, bool) {
	for idx := range sessions {
		found := sessions[idx]
		if found.Name == name {
			return found, true
		}
	}
	return state.Session{}, false
}

func (c *coordinator) cohortSize(sessions []state.Session, parent string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	count := 0
	for idx := range sessions {
		s := &sessions[idx]
		if s.Parent == parent && !c.isOrphanLocked(s) {
			count++
		}
	}
	return count
}

func (c *coordinator) markOrphan(name string) {
	orphan, _ := c.findSession(name)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.orphans[name] = orphan.Incarnation
}

func (c *coordinator) unmarkOrphan(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.orphans, name)
}

func (c *coordinator) isOrphan(session *state.Session) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isOrphanLocked(session)
}

func (c *coordinator) isOrphanLocked(session *state.Session) bool {
	incarnation, marked := c.orphans[session.Name]
	return marked && incarnation == session.Incarnation
}

type spawnPlan struct {
	parent     string
	vendor     string
	backend    string
	cmd        string
	model      string
	approvals  string
	beforeSeed func(reviewer string) error
}

type delegation struct {
	approvals  string
	beforeSeed func(reviewer string) error
}

func (p spawnPlan) checkedVendor() string {
	if p.backend != "" {
		return p.backend
	}
	return p.vendor
}

func (p spawnPlan) params(name, role string) map[string]any {
	return map[string]any{clitext.ParamName: name, clitext.ParamRole: role, clitext.ParamModel: p.model}
}

func (c *coordinator) spawn(ctx context.Context, from state.Session, toAgent, task string, plan spawnPlan) (string, error) {
	if err := c.requireCleanSource(ctx, from); err != nil {
		return "", err
	}
	approvals, err := c.delegatePosture(from, plan.approvals)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.CoordinationWrap, nil)
	}
	plan.approvals = approvals
	bName, err := c.reserveSpawnName(ctx, from, toAgent, plan)
	if err != nil {
		return "", err
	}
	fromBranch, err := c.sessionBranch(ctx, from)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.CoordinationWrap, nil)
	}
	c.unmarkOrphan(bName)
	if contracts.PrincipalFrom(ctx) == "" {
		ctx = WithLocalOperator(ctx)
	}
	if _, err := c.creator.CreateCoordinated(ctx, contracts.CreateSession{
		Name:    bName,
		Project: from.Project,
		Cmd:     plan.cmd,
		Agent:   toAgent,
		Base:    fromBranch,
		Parent:  plan.parent,
	}, plan.vendor, plan.model); err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.CoordinationCreate, map[string]any{clitext.ParamName: bName})
	}
	if err := c.seedSpawn(ctx, from, bName, task, plan); err != nil {
		return "", err
	}
	return bName, nil
}

func (c *coordinator) reserveSpawnName(ctx context.Context, from state.Session, toAgent string, plan spawnPlan) (string, error) {
	bName, err := c.freeSpawnName(ctx, from, from.Name+"-"+toAgent)
	if err != nil {
		return "", err
	}
	if err := c.checkSpawnMode(bName, plan); err != nil {
		return "", err
	}
	return bName, nil
}

func (c *coordinator) requireCleanSource(ctx context.Context, from state.Session) error {
	if from.Worktree == "" {
		return c.messages.CausedFailure(i18n.English, &noIsolatedWorktreeError{Session: from.Name}, clitext.CoordinationWrap, nil)
	}
	clean, err := c.wt.IsCleanAt(ctx, from.Worktree)
	if err != nil {
		return c.messages.CausedFailure(i18n.English, err, clitext.CoordinationWrap, nil)
	}
	if !clean {
		return c.messages.CausedFailure(i18n.English, &uncommittedError{Role: roleSession, Name: from.Name}, clitext.CoordinationRefused, nil)
	}
	return nil
}

func (c *coordinator) freeSpawnName(ctx context.Context, from state.Session, base string) (string, error) {
	name := base
	for attempt := 2; ; attempt++ {
		exists, err := c.wt.BranchExistsAt(ctx, from.Worktree, c.wt.Branch(name))
		if err != nil {
			return "", c.messages.CausedFailure(i18n.English, err, clitext.CoordinationWrap, nil)
		}
		if !exists {
			return name, nil
		}
		if attempt > maxSpawnNameProbes {
			return "", c.messages.CausedFailure(i18n.English, &freeNameExhaustedError{Base: base, Tries: maxSpawnNameProbes}, clitext.CoordinationWrap, nil)
		}
		name = fmt.Sprintf("%s-%d", base, attempt)
	}
}

func (c *coordinator) checkSpawnMode(name string, plan spawnPlan) error {
	if plan.approvals == "" {
		return nil
	}
	if err := c.workerMode(name, plan.checkedVendor(), plan.approvals); err != nil {
		return c.messages.CausedFailure(i18n.English, err, clitext.CoordinationWrap, nil)
	}
	return nil
}

func (c *coordinator) seedSpawn(ctx context.Context, from state.Session, name, task string, plan spawnPlan) error {
	if plan.beforeSeed != nil {
		if err := plan.beforeSeed(name); err != nil {
			return c.abandonSpawn(ctx, name, err)
		}
	}
	if capErr := c.recheckSpawnCap(from, plan.approvals); capErr != nil {
		return c.abandonSpawn(ctx, name, capErr)
	}
	if plan.approvals != "" {
		if postureErr := c.posture(ctx, name, plan.approvals); postureErr != nil {
			return c.abandonSpawn(ctx, name, postureErr)
		}
	}
	if !c.seedWithRetry(ctx, name, task, spawnSender(plan)) {
		return c.rollbackSeed(ctx, name)
	}
	return nil
}

func spawnSender(plan spawnPlan) backlog.Handoff {
	if plan.parent == "" {
		return backlog.Handoff{}
	}
	return backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: plan.parent, Genre: exchange.Brief}}
}

func (c *coordinator) abandonSpawn(ctx context.Context, name string, cause error) error {
	if _, rollbackErr := c.closer.Close(context.WithoutCancel(ctx), name, true); rollbackErr != nil {
		c.markOrphan(name)
		orphan := &orphanedSessionError{messages: c.messages, Session: name, seed: cause, rollback: rollbackErr}
		return c.messages.CausedFailure(i18n.English, orphan, clitext.CoordinationWrap, nil)
	}
	return c.messages.CausedFailure(i18n.English, cause, clitext.CoordinationWrap, nil)
}

func (c *coordinator) rollbackSeed(ctx context.Context, name string) error {
	seedErr := &seedTimedOutError{messages: c.messages, Session: name}
	if _, rollbackErr := c.closer.Close(context.WithoutCancel(ctx), name, true); rollbackErr != nil {
		c.markOrphan(name)
		orphan := &orphanedSessionError{messages: c.messages, Session: name, seed: seedErr, rollback: rollbackErr}
		return c.messages.CausedFailure(i18n.English, orphan, clitext.CoordinationWrap, nil)
	}
	return c.messages.CausedFailure(i18n.English, seedErr, clitext.CoordinationWrap, nil)
}

func (c *coordinator) sessionBranch(ctx context.Context, sess state.Session) (string, error) {
	if sess.Worktree == "" {
		return c.wt.Branch(sess.Name), nil
	}
	return worktree.SessionBranch(ctx, c.wt, sess.Worktree)
}

func (c *coordinator) Handoff(ctx context.Context, req contracts.HandoffRequest) (string, error) {
	target, ok := c.agents.Get(req.ToAgent)
	if !ok {
		return "", c.messages.CausedFailure(i18n.English, &UnknownError{Kind: kindAgent, Name: req.ToAgent}, clitext.HandoffWrap, nil)
	}
	from, ok := c.findSession(req.FromSession)
	if !ok {
		return "", c.messages.CausedFailure(i18n.English, &NotFoundError{Kind: kindSession, Name: req.FromSession}, clitext.HandoffWrap, nil)
	}
	return c.spawn(ctx, from, req.ToAgent, req.Task, inheritedRuntimePlan(from, target))
}

func (c *coordinator) Delegate(ctx context.Context, req contracts.DelegateRequest) (string, error) {
	return c.delegate(ctx, req, delegation{})
}

func (c *coordinator) DelegateWithPosture(ctx context.Context, req contracts.DelegateRequest, approvals string) (string, error) {
	return c.delegate(ctx, req, delegation{approvals: approvals})
}

func (c *coordinator) DelegateRecording(ctx context.Context, req contracts.DelegateRequest, beforeSeed func(reviewer string) error) (string, error) {
	return c.delegate(ctx, req, delegation{beforeSeed: beforeSeed})
}

func (c *coordinator) delegate(ctx context.Context, req contracts.DelegateRequest, how delegation) (string, error) {
	name, role, err := splitAgentRole(req.ToAgent, req.Role)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.DelegateWrap, nil)
	}
	if role == "" && req.Model != "" {
		return "", c.messages.CausedFailure(i18n.English, &modelWithoutRoleError{Agent: name, Model: req.Model}, clitext.DelegateWrap, nil)
	}
	target, ok := c.agents.Get(name)
	if !ok {
		return "", c.messages.CausedFailure(i18n.English, &UnknownError{Kind: kindAgent, Name: name}, clitext.DelegateWrap, nil)
	}
	from, ok := c.findSession(req.FromSession)
	if !ok {
		return "", c.messages.CausedFailure(i18n.English, &NotFoundError{Kind: kindLead, Name: req.FromSession}, clitext.DelegateWrap, nil)
	}
	if role != "" {
		return c.delegateAsRole(ctx, from, name, role, req.Model, req.Task, target, how)
	}
	plan := inheritedRuntimePlan(from, target)
	plan.parent = req.FromSession
	plan.approvals = how.approvals
	plan.beforeSeed = how.beforeSeed
	return c.spawn(ctx, from, name, req.Task, plan)
}

func inheritedRuntimePlan(from state.Session, target agent.Agent) spawnPlan {
	if target.Backend != "" {
		return spawnPlan{backend: target.Backend}
	}
	plan := spawnPlan{backend: from.Vendor, vendor: from.Vendor}
	if target.Cmd == "" {
		plan.cmd = from.Cmd
	}
	return plan
}

func splitAgentRole(toAgent, role string) (string, string, error) {
	name, slashRole, hasSlash := strings.Cut(toAgent, "/")
	switch {
	case name == "":
		return "", "", &noAgentNameError{}
	case hasSlash && slashRole == "":
		return "", "", &emptySlashRoleError{Agent: name}
	case slashRole == "" || slashRole == role:
		return name, role, nil
	case role == "":
		return name, slashRole, nil
	default:
		return "", "", &roleConflictError{Agent: name, Role: role, Slash: slashRole}
	}
}

func (c *coordinator) delegateAsRole(ctx context.Context, from state.Session, name, role, model, task string, target agent.Agent, how delegation) (string, error) {
	plan, err := c.resolveRole(clitext.DelegateWrap, from, name, role, model, target)
	if err != nil {
		return "", err
	}
	plan.approvals = how.approvals
	plan.beforeSeed = how.beforeSeed
	worker, err := c.spawn(ctx, from, name, task, plan)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.DelegateRole, plan.params(name, role))
	}
	return worker, nil
}

func (c *coordinator) resolveRole(operation clitext.Key, from state.Session, name, role, requestedModel string, target agent.Agent) (spawnPlan, error) {
	if target.WorkerModelsErr != nil {
		return spawnPlan{}, c.messages.CausedFailure(i18n.English, &workerModelsError{messages: c.messages, Agent: name, Cause: target.WorkerModelsErr}, operation, nil)
	}
	model, ok := target.WorkerModels[role]
	if !ok {
		return spawnPlan{}, c.messages.CausedFailure(i18n.English, &unknownWorkerRoleError{Agent: name, Role: role}, operation, nil)
	}
	if requestedModel != "" && requestedModel != model {
		return spawnPlan{}, c.messages.CausedFailure(i18n.English, &roleModelMismatchError{Agent: name, Role: role, Requested: requestedModel, Mapped: model}, operation, nil)
	}
	vendor := target.Backend
	if vendor == "" {
		vendor = from.Vendor
	}
	if vendor == "" {
		return spawnPlan{}, c.messages.CausedFailure(i18n.English, &noVendorRoleError{Agent: name, Role: role, Model: model}, operation, nil)
	}
	return spawnPlan{parent: from.Name, vendor: vendor, model: model}, nil
}

func (c *coordinator) Report(ctx context.Context, req contracts.ReportRequest) (string, error) {
	sessions := c.sessions.SnapshotSessions()
	from, ok := findByName(sessions, req.FromSession)
	if !ok {
		return "", c.messages.CausedFailure(i18n.English, &UnknownError{Kind: kindWorker, Name: req.FromSession}, clitext.ReportWrap, nil)
	}
	if c.isOrphan(&from) {
		return "", c.messages.CausedFailure(i18n.English, &orphanReportError{messages: c.messages, Session: from.Name}, clitext.ReportWrap, nil)
	}
	if from.Parent == "" {
		return "", c.messages.CausedFailure(i18n.English, &noParentError{Session: req.FromSession}, clitext.ReportWrap, nil)
	}
	clean, err := c.wt.IsCleanAt(ctx, from.Worktree)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.ReportWrap, nil)
	}
	if !clean {
		return "", c.messages.CausedFailure(i18n.English, &uncommittedError{Role: roleSession, Name: req.FromSession}, clitext.ReportRefused, nil)
	}
	_, ok = findByName(sessions, from.Parent)
	if !ok {
		return "", c.messages.CausedFailure(i18n.English, &NotFoundError{Kind: "parent", Name: from.Parent}, clitext.ReportWrap, nil)
	}

	branch, err := c.sessionBranch(ctx, from)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.ReportWrap, nil)
	}

	leave, entered := c.enterDelivery(ctx, from.Parent)
	if !entered {
		return "", c.messages.CausedFailure(i18n.English, &deliveryTimeoutError{Role: roleParent, Name: from.Parent}, clitext.ReportWrap, nil)
	}
	defer leave()

	c.mu.Lock()
	if c.reported[from.Parent] == nil {
		c.reported[from.Parent] = make(map[string]bool)
	}
	wasReported := c.reported[from.Parent][req.FromSession]
	c.reported[from.Parent][req.FromSession] = true
	done := len(c.reported[from.Parent])
	sealed, isSealed := c.expected[from.Parent]
	c.mu.Unlock()

	var total int
	if isSealed {
		total = sealed
	} else {
		total = c.cohortSize(sessions, from.Parent)
	}

	msg := reportMessage(req.FromSession, branch, req.Summary, done, total, isSealed)
	if !c.seedWithRetry(ctx, from.Parent, msg, backlog.Handoff{Exchange: exchange.Exchange{From: req.FromSession, Genre: exchange.Report}}) {
		if !wasReported {
			c.unmarkReported(from.Parent, req.FromSession)
		}
		return "", c.messages.CausedFailure(i18n.English, &deliveryTimeoutError{Role: roleParent, Name: from.Parent}, clitext.ReportWrap, nil)
	}
	c.markTaskDone(from.Name)
	return from.Parent, nil
}

func (c *coordinator) markTaskDone(session string) {
	if c.markDone == nil {
		return
	}
	if err := c.markDone(session, true); err != nil {
		slog.Warn("task done mark not saved", "session", session, "err", err)
	}
}

func reportMessage(worker, branch, summary string, done, total int, sealed bool) string {
	msg := fmt.Sprintf("%s a terminé sur %s (%d/%d): %s", worker, branch, done, total, summary)
	if done < total {
		return msg
	}
	if sealed {
		return msg + ", cohorte complète"
	}
	return msg + ", tous les workers ont livré"
}

func (c *coordinator) unmarkReported(parent, worker string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.reported[parent], worker)
}

func (c *coordinator) enterDelivery(ctx context.Context, parent string) (func(), bool) {
	gate := c.deliveryGate(parent)
	select {
	case gate <- struct{}{}:
		return func() { <-gate }, true
	case <-ctx.Done():
		return nil, false
	}
}

func (c *coordinator) deliveryGate(parent string) chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	gate, ok := c.gates[parent]
	if !ok {
		gate = make(chan struct{}, 1)
		c.gates[parent] = gate
	}
	return gate
}

func (c *coordinator) Merge(ctx context.Context, req contracts.MergeRequest) (string, error) {
	sessions := c.sessions.SnapshotSessions()
	lead, ok := findByName(sessions, req.FromSession)
	if !ok {
		return "", c.messages.CausedFailure(i18n.English, &NotFoundError{Kind: kindLead, Name: req.FromSession}, clitext.MergeWrap, nil)
	}
	worker, ok := findByName(sessions, req.Worker)
	if !ok {
		return "", c.messages.CausedFailure(i18n.English, &NotFoundError{Kind: kindWorker, Name: req.Worker}, clitext.MergeWrap, nil)
	}
	if worker.Parent != req.FromSession {
		return "", c.messages.CausedFailure(i18n.English, &notAWorkerError{Worker: req.Worker, Lead: req.FromSession}, clitext.MergeRefused, nil)
	}
	wClean, err := c.wt.IsCleanAt(ctx, worker.Worktree)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.MergeWrap, nil)
	}
	if !wClean {
		return "", c.messages.CausedFailure(i18n.English, &uncommittedError{Role: roleWorker, Name: req.Worker}, clitext.MergeRefused, nil)
	}
	lClean, err := c.wt.IsCleanAt(ctx, lead.Worktree)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.MergeWrap, nil)
	}
	if !lClean {
		return "", c.messages.CausedFailure(i18n.English, &uncommittedError{Role: roleLead, Name: req.FromSession}, clitext.MergeRefused, nil)
	}

	workerBranch, err := c.sessionBranch(ctx, worker)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.MergeWrap, nil)
	}
	outcome, conflicts, err := c.wt.MergeInto(ctx, lead.Worktree, workerBranch)
	if err != nil {
		return "", c.messages.CausedFailure(i18n.English, err, clitext.MergeWrap, nil)
	}
	lang := sessionLanguage(lead, i18n.French)
	var msg string
	switch outcome {
	case worktree.MergeApplied:
		msg = c.messages.For(lang).Text(clitext.CoordinationMergeApplied, map[string]any{clitext.ParamWorker: req.Worker, clitext.ParamLead: req.FromSession})
	case worktree.MergeUpToDate:
		msg = c.messages.For(lang).Text(clitext.CoordinationMergeUpToDate, map[string]any{clitext.ParamWorker: req.Worker, clitext.ParamLead: req.FromSession})
	case worktree.MergeConflict:
		msg = c.messages.For(lang).Text(clitext.CoordinationMergeConflict, map[string]any{clitext.ParamWorker: req.Worker, clitext.ParamConflicts: strings.Join(conflicts, ", ")})
	}
	if !c.seedWithRetry(ctx, req.FromSession, msg, backlog.Handoff{Exchange: exchange.Exchange{From: req.Worker, Genre: exchange.Merge}}) {
		return "", c.messages.CausedFailure(i18n.English, &deliveryTimeoutError{Role: roleLead, Name: req.FromSession}, clitext.MergeWrap, nil)
	}
	return req.FromSession, nil
}

func (c *coordinator) Seal(_ context.Context, req contracts.SealRequest) (string, error) {
	sessions := c.sessions.SnapshotSessions()
	if _, ok := findByName(sessions, req.FromSession); !ok {
		return "", c.messages.CausedFailure(i18n.English, &NotFoundError{Kind: kindLead, Name: req.FromSession}, clitext.SealWrap, nil)
	}
	if req.Expected <= 0 {
		return "", errSealExpectedPositive
	}
	cohort := c.cohortSize(sessions, req.FromSession)
	if req.Expected < cohort {
		return "", c.messages.CausedFailure(i18n.English, &sealBelowCohortError{Expected: req.Expected, Cohort: cohort}, clitext.SealRefused, nil)
	}
	c.mu.Lock()
	c.expected[req.FromSession] = req.Expected
	c.mu.Unlock()
	return req.FromSession, nil
}

func (c *coordinator) FanOut(ctx context.Context, req contracts.FanOutRequest) ([]string, error) {
	name, role, err := splitAgentRole(req.ToAgent, req.Role)
	if err != nil {
		return nil, c.messages.CausedFailure(i18n.English, err, clitext.FanoutWrap, nil)
	}
	target, ok := c.agents.Get(name)
	if !ok {
		return nil, c.messages.CausedFailure(i18n.English, &UnknownError{Kind: kindAgent, Name: name}, clitext.FanoutWrap, nil)
	}
	sessions := c.sessions.SnapshotSessions()
	lead, ok := findByName(sessions, req.FromSession)
	if !ok {
		return nil, c.messages.CausedFailure(i18n.English, &NotFoundError{Kind: kindLead, Name: req.FromSession}, clitext.FanoutWrap, nil)
	}
	if len(req.Tasks) == 0 {
		return nil, errFanoutNoTasks
	}
	plan := inheritedRuntimePlan(lead, target)
	plan.parent = req.FromSession
	if role != "" {
		resolved, err := c.resolveRole(clitext.FanoutWrap, lead, name, role, "", target)
		if err != nil {
			return nil, err
		}
		plan = resolved
	}
	preexisting := c.cohortSize(sessions, req.FromSession)
	var spawned []string
	var spawnErr error
	for _, task := range req.Tasks {
		worker, err := c.spawn(ctx, lead, name, task, plan)
		if err != nil {
			spawnErr = err
			break
		}
		spawned = append(spawned, worker)
	}
	if len(spawned) > 0 {
		c.mu.Lock()
		c.expected[req.FromSession] = preexisting + len(spawned)
		c.mu.Unlock()
	}
	return spawned, spawnErr
}

func (c *coordinator) Route(ctx context.Context, req contracts.RouteRequest) (string, string, error) {
	if strings.TrimSpace(req.Task) == "" {
		return "", "", errRouteEmptyTask
	}
	from, ok := c.findSession(req.FromSession)
	if !ok {
		return "", "", c.messages.CausedFailure(i18n.English, &NotFoundError{Kind: kindLead, Name: req.FromSession}, clitext.RouteWrap, nil)
	}
	roster, err := c.agents.List()
	if err != nil {
		return "", "", c.messages.CausedFailure(i18n.English, err, clitext.RouteWrap, nil)
	}
	if req.Role != "" {
		return c.routeAsRole(ctx, from, roster, req)
	}
	chosen, ok := pickAgent(roster, req.Task)
	if !ok {
		return "", "", errRouteNoAgent
	}
	target := agentNamed(roster, chosen)
	plan := inheritedRuntimePlan(from, target)
	plan.parent = req.FromSession
	session, err := c.spawn(ctx, from, chosen, req.Task, plan)
	if err != nil {
		return "", "", err
	}
	return chosen, session, nil
}

func (c *coordinator) routeAsRole(ctx context.Context, from state.Session, roster []agent.Agent, req contracts.RouteRequest) (string, string, error) {
	var readable, broken []agent.Agent
	for idx := range roster {
		candidate := roster[idx]
		if candidate.WorkerModelsErr != nil {
			broken = append(broken, candidate)
		} else if _, declared := candidate.WorkerModels[req.Role]; declared {
			readable = append(readable, candidate)
		}
	}
	chosen, ok := pickAgent(readable, req.Task)
	if !ok {
		chosen, ok = pickAgent(broken, req.Task)
	}
	if !ok {
		return "", "", c.messages.CausedFailure(i18n.English, &noRoleAgentError{Role: req.Role}, clitext.RouteWrap, nil)
	}
	target := agentNamed(roster, chosen)
	plan, err := c.resolveRole(clitext.RouteWrap, from, chosen, req.Role, "", target)
	if err != nil {
		return "", "", err
	}
	session, err := c.spawn(ctx, from, chosen, req.Task, plan)
	if err != nil {
		return "", "", c.messages.CausedFailure(i18n.English, err, clitext.RouteWrap, nil)
	}
	return chosen, session, nil
}

func agentNamed(roster []agent.Agent, name string) agent.Agent {
	for idx := range roster {
		if roster[idx].Name == name {
			return roster[idx]
		}
	}
	return agent.Agent{}
}

func (c *coordinator) forget(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.reported, name)
	delete(c.expected, name)
	delete(c.orphans, name)
	for parent, workers := range c.reported {
		delete(workers, name)
		if len(workers) == 0 {
			delete(c.reported, parent)
		}
	}
}

func (c *coordinator) seedWithRetry(ctx context.Context, session, task string, handoff backlog.Handoff) bool {
	for range seedAttempts {
		if c.seed(session, task, handoff) {
			return true
		}
		select {
		case <-ctx.Done():
			c.refuseSeed(session, task, handoff)
			return false
		case <-time.After(seedBackoff):
		}
	}
	c.refuseSeed(session, task, handoff)
	return false
}

func (c *coordinator) refuseSeed(session, task string, handoff backlog.Handoff) {
	if c.refuse != nil {
		c.refuse(session, task, handoff)
	}
}
