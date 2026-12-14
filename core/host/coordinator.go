package host

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/localized"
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

const (
	leadParam   = "Lead"
	workerParam = "Worker"
)

type coordinator struct {
	messages *hostMessages
	creator  sessionCreator
	agents   agentLookup
	wt       cleanBrancher
	sessions sessionLister
	closer   sessionCloser
	seed     func(session, task string) bool

	mu       sync.Mutex
	reported map[string]map[string]bool
	expected map[string]int
	gates    map[string]chan struct{}
	orphans  map[string]string
}

func newCoordinator(messages *hostMessages, creator sessionCreator, agents agentLookup, worktrees cleanBrancher, sessions sessionLister, closer sessionCloser, seed func(string, string) bool) *coordinator {
	return &coordinator{
		messages: messages, creator: creator, agents: agents, wt: worktrees, sessions: sessions, closer: closer, seed: seed,
		reported: make(map[string]map[string]bool),
		expected: make(map[string]int),
		gates:    make(map[string]chan struct{}),
		orphans:  make(map[string]string),
	}
}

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
	parent string
	vendor string
	cmd    string
	model  string
}

func (p spawnPlan) params(name, role string) map[string]any {
	return map[string]any{nameParam: name, roleParam: role, modelParam: p.model}
}

func (c *coordinator) spawn(ctx context.Context, from state.Session, toAgent, task string, plan spawnPlan) (string, error) {
	if from.Worktree == "" {
		return "", wrapHost(c.messages, &noIsolatedWorktreeError{Session: from.Name}, "coordination.wrap", nil)
	}
	clean, err := c.wt.IsCleanAt(ctx, from.Worktree)
	if err != nil {
		return "", wrapHost(c.messages, err, "coordination.wrap", nil)
	}
	if !clean {
		return "", wrapHost(c.messages, &uncommittedError{Role: roleSession, Name: from.Name}, "coordination.refused", nil)
	}

	base := from.Name + "-" + toAgent
	bName := base
	for attempt := 2; ; attempt++ {
		exists, existsErr := c.wt.BranchExistsAt(ctx, from.Worktree, c.wt.Branch(bName))
		if existsErr != nil {
			return "", wrapHost(c.messages, existsErr, "coordination.wrap", nil)
		}
		if !exists {
			break
		}
		if attempt > maxSpawnNameProbes {
			return "", wrapHost(c.messages, &freeNameExhaustedError{Base: base, Tries: maxSpawnNameProbes}, "coordination.wrap", nil)
		}
		bName = fmt.Sprintf("%s-%d", base, attempt)
	}

	fromBranch, err := c.sessionBranch(ctx, from)
	if err != nil {
		return "", wrapHost(c.messages, err, "coordination.wrap", nil)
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
		return "", wrapHost(c.messages, err, "coordination.create", map[string]any{nameParam: bName})
	}
	if !c.seedWithRetry(ctx, bName, task) {
		return "", c.rollbackSeed(ctx, bName)
	}
	return bName, nil
}

func (c *coordinator) rollbackSeed(ctx context.Context, name string) error {
	seedErr := &seedTimedOutError{messages: c.messages, Session: name}
	if _, rollbackErr := c.closer.Close(context.WithoutCancel(ctx), name, true); rollbackErr != nil {
		c.markOrphan(name)
		orphan := &orphanedSessionError{messages: c.messages, Session: name, seed: seedErr, rollback: rollbackErr}
		return wrapHost(c.messages, orphan, "coordination.wrap", nil)
	}
	return wrapHost(c.messages, seedErr, "coordination.wrap", nil)
}

func (c *coordinator) sessionBranch(ctx context.Context, sess state.Session) (string, error) {
	if sess.Worktree == "" {
		return c.wt.Branch(sess.Name), nil
	}
	return worktree.SessionBranch(ctx, c.wt, sess.Worktree)
}

func (c *coordinator) Handoff(ctx context.Context, req contracts.HandoffRequest) (string, error) {
	if _, ok := c.agents.Get(req.ToAgent); !ok {
		return "", wrapHost(c.messages, &UnknownError{Kind: kindAgent, Name: req.ToAgent}, "handoff.wrap", nil)
	}
	from, ok := c.findSession(req.FromSession)
	if !ok {
		return "", wrapHost(c.messages, &NotFoundError{Kind: kindSession, Name: req.FromSession}, "handoff.wrap", nil)
	}
	return c.spawn(ctx, from, req.ToAgent, req.Task, spawnPlan{})
}

func (c *coordinator) Delegate(ctx context.Context, req contracts.DelegateRequest) (string, error) {
	name, role, err := splitAgentRole(req.ToAgent, req.Role)
	if err != nil {
		return "", wrapHost(c.messages, err, "delegate.wrap", nil)
	}
	if role == "" && req.Model != "" {
		return "", wrapHost(c.messages, &modelWithoutRoleError{Agent: name, Model: req.Model}, "delegate.wrap", nil)
	}
	target, ok := c.agents.Get(name)
	if !ok {
		return "", wrapHost(c.messages, &UnknownError{Kind: kindAgent, Name: name}, "delegate.wrap", nil)
	}
	from, ok := c.findSession(req.FromSession)
	if !ok {
		return "", wrapHost(c.messages, &NotFoundError{Kind: kindLead, Name: req.FromSession}, "delegate.wrap", nil)
	}
	if role != "" {
		return c.delegateAsRole(ctx, from, name, role, req.Model, req.Task, target)
	}
	plan := spawnPlan{parent: req.FromSession}
	if target.Backend == "" {
		plan.vendor = from.Vendor
		if target.Cmd == "" {
			plan.cmd = from.Cmd
		}
	}
	return c.spawn(ctx, from, name, req.Task, plan)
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

func (c *coordinator) delegateAsRole(ctx context.Context, from state.Session, name, role, model, task string, target agent.Agent) (string, error) {
	plan, err := c.resolveRole("delegate.wrap", from, name, role, model, target)
	if err != nil {
		return "", err
	}
	worker, err := c.spawn(ctx, from, name, task, plan)
	if err != nil {
		return "", wrapHost(c.messages, err, "delegate.role", plan.params(name, role))
	}
	return worker, nil
}

func (c *coordinator) resolveRole(operation localized.Key, from state.Session, name, role, requestedModel string, target agent.Agent) (spawnPlan, error) {
	if target.WorkerModelsErr != nil {
		return spawnPlan{}, wrapHost(c.messages, &workerModelsError{messages: c.messages, Agent: name, Cause: target.WorkerModelsErr}, operation, nil)
	}
	model, ok := target.WorkerModels[role]
	if !ok {
		return spawnPlan{}, wrapHost(c.messages, &unknownWorkerRoleError{Agent: name, Role: role}, operation, nil)
	}
	if requestedModel != "" && requestedModel != model {
		return spawnPlan{}, wrapHost(c.messages, &roleModelMismatchError{Agent: name, Role: role, Requested: requestedModel, Mapped: model}, operation, nil)
	}
	vendor := target.Backend
	if vendor == "" {
		vendor = from.Vendor
	}
	if vendor == "" {
		return spawnPlan{}, wrapHost(c.messages, &noVendorRoleError{Agent: name, Role: role, Model: model}, operation, nil)
	}
	return spawnPlan{parent: from.Name, vendor: vendor, model: model}, nil
}

func (c *coordinator) Report(ctx context.Context, req contracts.ReportRequest) (string, error) {
	sessions := c.sessions.SnapshotSessions()
	from, ok := findByName(sessions, req.FromSession)
	if !ok {
		return "", wrapHost(c.messages, &UnknownError{Kind: kindWorker, Name: req.FromSession}, "report.wrap", nil)
	}
	if c.isOrphan(&from) {
		return "", wrapHost(c.messages, &orphanReportError{messages: c.messages, Session: from.Name}, "report.wrap", nil)
	}
	if from.Parent == "" {
		return "", wrapHost(c.messages, &noParentError{Session: req.FromSession}, "report.wrap", nil)
	}
	clean, err := c.wt.IsCleanAt(ctx, from.Worktree)
	if err != nil {
		return "", wrapHost(c.messages, err, "report.wrap", nil)
	}
	if !clean {
		return "", wrapHost(c.messages, &uncommittedError{Role: roleSession, Name: req.FromSession}, "report.refused", nil)
	}
	_, ok = findByName(sessions, from.Parent)
	if !ok {
		return "", wrapHost(c.messages, &NotFoundError{Kind: "parent", Name: from.Parent}, "report.wrap", nil)
	}

	branch, err := c.sessionBranch(ctx, from)
	if err != nil {
		return "", wrapHost(c.messages, err, "report.wrap", nil)
	}

	leave, entered := c.enterDelivery(ctx, from.Parent)
	if !entered {
		return "", wrapHost(c.messages, &deliveryTimeoutError{Role: roleParent, Name: from.Parent}, "report.wrap", nil)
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
	if !c.seedWithRetry(ctx, from.Parent, msg) {
		if !wasReported {
			c.unmarkReported(from.Parent, req.FromSession)
		}
		return "", wrapHost(c.messages, &deliveryTimeoutError{Role: roleParent, Name: from.Parent}, "report.wrap", nil)
	}
	return from.Parent, nil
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
		return "", wrapHost(c.messages, &NotFoundError{Kind: kindLead, Name: req.FromSession}, "merge.wrap", nil)
	}
	worker, ok := findByName(sessions, req.Worker)
	if !ok {
		return "", wrapHost(c.messages, &NotFoundError{Kind: kindWorker, Name: req.Worker}, "merge.wrap", nil)
	}
	if worker.Parent != req.FromSession {
		return "", wrapHost(c.messages, &notAWorkerError{Worker: req.Worker, Lead: req.FromSession}, "merge.refused", nil)
	}
	wClean, err := c.wt.IsCleanAt(ctx, worker.Worktree)
	if err != nil {
		return "", wrapHost(c.messages, err, "merge.wrap", nil)
	}
	if !wClean {
		return "", wrapHost(c.messages, &uncommittedError{Role: roleWorker, Name: req.Worker}, "merge.refused", nil)
	}
	lClean, err := c.wt.IsCleanAt(ctx, lead.Worktree)
	if err != nil {
		return "", wrapHost(c.messages, err, "merge.wrap", nil)
	}
	if !lClean {
		return "", wrapHost(c.messages, &uncommittedError{Role: roleLead, Name: req.FromSession}, "merge.refused", nil)
	}

	workerBranch, err := c.sessionBranch(ctx, worker)
	if err != nil {
		return "", wrapHost(c.messages, err, "merge.wrap", nil)
	}
	outcome, conflicts, err := c.wt.MergeInto(ctx, lead.Worktree, workerBranch)
	if err != nil {
		return "", wrapHost(c.messages, err, "merge.wrap", nil)
	}
	lang := sessionLanguage(lead, i18n.French)
	var msg string
	switch outcome {
	case worktree.MergeApplied:
		msg = c.messages.text(lang, "coordination.merge_applied", map[string]any{workerParam: req.Worker, leadParam: req.FromSession})
	case worktree.MergeUpToDate:
		msg = c.messages.text(lang, "coordination.merge_up_to_date", map[string]any{workerParam: req.Worker, leadParam: req.FromSession})
	case worktree.MergeConflict:
		msg = c.messages.text(lang, "coordination.merge_conflict", map[string]any{workerParam: req.Worker, "Conflicts": strings.Join(conflicts, ", ")})
	}
	if !c.seedWithRetry(ctx, req.FromSession, msg) {
		return "", wrapHost(c.messages, &deliveryTimeoutError{Role: roleLead, Name: req.FromSession}, "merge.wrap", nil)
	}
	return req.FromSession, nil
}

func (c *coordinator) Seal(_ context.Context, req contracts.SealRequest) (string, error) {
	sessions := c.sessions.SnapshotSessions()
	if _, ok := findByName(sessions, req.FromSession); !ok {
		return "", wrapHost(c.messages, &NotFoundError{Kind: kindLead, Name: req.FromSession}, "seal.wrap", nil)
	}
	if req.Expected <= 0 {
		return "", errSealExpectedPositive
	}
	cohort := c.cohortSize(sessions, req.FromSession)
	if req.Expected < cohort {
		return "", wrapHost(c.messages, &sealBelowCohortError{Expected: req.Expected, Cohort: cohort}, "seal.refused", nil)
	}
	c.mu.Lock()
	c.expected[req.FromSession] = req.Expected
	c.mu.Unlock()
	return req.FromSession, nil
}

func (c *coordinator) FanOut(ctx context.Context, req contracts.FanOutRequest) ([]string, error) {
	name, role, err := splitAgentRole(req.ToAgent, req.Role)
	if err != nil {
		return nil, wrapHost(c.messages, err, "fanout.wrap", nil)
	}
	target, ok := c.agents.Get(name)
	if !ok {
		return nil, wrapHost(c.messages, &UnknownError{Kind: kindAgent, Name: name}, "fanout.wrap", nil)
	}
	sessions := c.sessions.SnapshotSessions()
	lead, ok := findByName(sessions, req.FromSession)
	if !ok {
		return nil, wrapHost(c.messages, &NotFoundError{Kind: kindLead, Name: req.FromSession}, "fanout.wrap", nil)
	}
	if len(req.Tasks) == 0 {
		return nil, errFanoutNoTasks
	}
	plan := spawnPlan{parent: req.FromSession}
	if role != "" {
		resolved, err := c.resolveRole("fanout.wrap", lead, name, role, "", target)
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
		return "", "", wrapHost(c.messages, &NotFoundError{Kind: kindLead, Name: req.FromSession}, "route.wrap", nil)
	}
	roster, err := c.agents.List()
	if err != nil {
		return "", "", wrapHost(c.messages, err, "route.wrap", nil)
	}
	if req.Role != "" {
		return c.routeAsRole(ctx, from, roster, req)
	}
	chosen, ok := pickAgent(roster, req.Task)
	if !ok {
		return "", "", errRouteNoAgent
	}
	session, err := c.spawn(ctx, from, chosen, req.Task, spawnPlan{parent: req.FromSession})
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
		return "", "", wrapHost(c.messages, &noRoleAgentError{Role: req.Role}, "route.wrap", nil)
	}
	target, _ := findAgent(roster, chosen)
	plan, err := c.resolveRole("route.wrap", from, chosen, req.Role, "", target)
	if err != nil {
		return "", "", err
	}
	session, err := c.spawn(ctx, from, chosen, req.Task, plan)
	if err != nil {
		return "", "", wrapHost(c.messages, err, "route.wrap", plan.params(chosen, req.Role))
	}
	return chosen, session, nil
}

func findAgent(roster []agent.Agent, name string) (agent.Agent, bool) {
	for idx := range roster {
		if roster[idx].Name == name {
			return roster[idx], true
		}
	}
	return agent.Agent{}, false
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

func (c *coordinator) seedWithRetry(ctx context.Context, session, task string) bool {
	for range seedAttempts {
		if c.seed(session, task) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(seedBackoff):
		}
	}
	return false
}
