package coordination

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

var errUnreadableRoles = errors.New("the worker roles cannot be read")

type workerCreator interface {
	Create(ctx context.Context, worker Worker) error
}

type sessionLister interface {
	All() []Session
}

type seeding func(session, task string, handoff backlog.Handoff) bool

type fakeCreator struct {
	spec Worker
	err  error
}

func (f *fakeCreator) Create(_ context.Context, worker Worker) error {
	f.spec = worker
	return f.err
}

type nthFailCreator struct {
	failAt int
	n      int
	last   Worker
}

func (c *nthFailCreator) Create(_ context.Context, worker Worker) error {
	c.n++
	c.last = worker
	if c.n == c.failAt {
		return fmt.Errorf("create boom at call %d", c.n)
	}
	return nil
}

type roleCreator struct {
	workers []Worker
}

func (r *roleCreator) Create(_ context.Context, worker Worker) error {
	r.workers = append(r.workers, worker)
	return nil
}

type fakeAgents struct {
	known    map[string]bool
	profiles map[string]Agent
	roster   []Agent
	refuse   func(person, name string) error
}

func (f fakeAgents) Require(person, name string) error {
	if f.refuse == nil {
		return nil
	}
	return f.refuse(person, name)
}

func (f fakeAgents) Get(name string) (Agent, bool) {
	if a, ok := f.profiles[name]; ok {
		return a, true
	}
	return Agent{}, f.known[name]
}

func (f fakeAgents) List() ([]Agent, error) {
	return f.roster, nil
}

type fakeWorktrees struct {
	clean        bool
	err          error
	branches     map[string]bool
	cleanBy      map[string]bool
	merge        MergeOutcome
	mergeConf    []string
	mergeErr     error
	mergedBranch string
	merged       bool
	branchErr    error
	branchAt     map[string]string
}

func (f *fakeWorktrees) IsClean(_ context.Context, path string) (bool, error) {
	if f.cleanBy != nil {
		return f.cleanBy[path], f.err
	}
	return f.clean, f.err
}

func (f *fakeWorktrees) Branch(name string) string { return "session/" + name }

func (f *fakeWorktrees) SessionBranch(_ context.Context, path string) (string, error) {
	if f.branchErr != nil {
		return "", f.branchErr
	}
	if branch, ok := f.branchAt[path]; ok {
		return branch, nil
	}
	return "session/" + filepath.Base(path), nil
}

func (f *fakeWorktrees) BranchExists(_ context.Context, _, branch string) (bool, error) {
	return f.branches[branch], nil
}

func (f *fakeWorktrees) Merge(_ context.Context, _, branch string) (Merge, error) {
	f.mergedBranch = branch
	f.merged = true
	return Merge{Outcome: f.merge, Conflicts: f.mergeConf}, f.mergeErr
}

func worktreesOf(t *testing.T, c *Coordinator) *fakeWorktrees {
	t.Helper()
	f, ok := c.Worktrees.(*fakeWorktrees)
	if !ok {
		t.Fatalf("worktrees are %T, want *fakeWorktrees", c.Worktrees)
	}
	return f
}

type fakeSessions struct{ list []Session }

func (f fakeSessions) All() []Session { return f.list }

type growingSessions struct{ list []Session }

func (g *growingSessions) All() []Session {
	return append([]Session(nil), g.list...)
}

func (g *growingSessions) remove(name string) {
	kept := g.list[:0]
	for idx := range g.list {
		if g.list[idx].Name != name {
			kept = append(kept, g.list[idx])
		}
	}
	g.list = kept
}

type growingCreator struct {
	sessions *growingSessions
	wt       *fakeWorktrees
}

func (g growingCreator) Create(_ context.Context, worker Worker) error {
	g.sessions.list = append(g.sessions.list, Session{Name: worker.Name, Project: worker.Project, Parent: worker.Parent, Worktree: "/wt/" + worker.Name})
	g.wt.branches[g.wt.Branch(worker.Name)] = true
	return nil
}

type fakeCloser struct {
	closed []string
	done   []string
	err    error
}

func (f *fakeCloser) MarkDone(name string) {
	f.done = append(f.done, name)
}

func (f *fakeCloser) Abandon(_ context.Context, name string) error {
	f.closed = append(f.closed, name)
	return f.err
}

type fakeLifecycle struct {
	sessionLister
	workerCreator
	*fakeCloser
}

type fakePostures struct {
	standing string
	check    func(worker, vendor, mode string) error
	set      func(worker, mode string) error
}

func (p *fakePostures) Grant(leadMode, requested string) (string, error) {
	return approval.NewDelegation(leadMode, p.standing).Grant(requested)
}

func (p *fakePostures) Allow(leadMode, granted string) error {
	return approval.NewDelegation(leadMode, p.standing).Allow(granted)
}

func (p *fakePostures) Check(worker, vendor, mode string) error {
	if p.check == nil {
		return nil
	}
	return p.check(worker, vendor, mode)
}

func (p *fakePostures) Set(_ context.Context, worker, mode string) error {
	if p.set == nil {
		return nil
	}
	return p.set(worker, mode)
}

type fakeInbox struct {
	seed    seeding
	refused []string
}

func (i *fakeInbox) SeedAttempt(session, text string, handoff backlog.Handoff) bool {
	return i.seed(session, text, handoff)
}

func (i *fakeInbox) RefuseSeed(session, _ string, _ backlog.Handoff) {
	i.refused = append(i.refused, session)
}

func newCoordinator(cr workerCreator, agents fakeAgents, worktrees *fakeWorktrees, sessions sessionLister, closer *fakeCloser, seed seeding) *Coordinator {
	return New(Needs{
		Messages:  clitext.NewMessages(),
		Sessions:  fakeLifecycle{sessionLister: sessions, workerCreator: cr, fakeCloser: closer},
		Agents:    agents,
		Worktrees: worktrees,
		Postures:  &fakePostures{},
		Inbox:     &fakeInbox{seed: seed},
		Cohorts:   NewCohorts(),
	})
}

func seededInto(seeded *[]string) seeding {
	return func(session, task string, _ backlog.Handoff) bool {
		*seeded = append(*seeded, session+"|"+task)
		return true
	}
}

func newTestCoordinator(cr *fakeCreator, known []string, clean bool, sessions []Session, seeded *[]string) *Coordinator {
	return newTestCoordinatorFull(cr, known, clean, sessions, seeded, nil, &fakeCloser{})
}

func newTestCoordinatorFull(cr *fakeCreator, known []string, clean bool, sessions []Session, seeded *[]string, branches map[string]bool, closer *fakeCloser) *Coordinator {
	km := make(map[string]bool)
	for _, k := range known {
		km[k] = true
	}
	return newCoordinator(cr, fakeAgents{known: km}, &fakeWorktrees{clean: clean, branches: branches}, fakeSessions{list: sessions}, closer, seededInto(seeded))
}

func newRoleCoordinator(cr workerCreator, target Agent, lead Session, seeded *[]string) *Coordinator {
	return newCoordinator(cr, fakeAgents{profiles: map[string]Agent{target.Name: target}}, &fakeWorktrees{clean: true},
		fakeSessions{list: []Session{lead}}, &fakeCloser{}, seededInto(seeded))
}

func routeCoordinator(cr workerCreator, roster []Agent, lead Session, seeded *[]string) *Coordinator {
	profiles := make(map[string]Agent, len(roster))
	for idx := range roster {
		profiles[roster[idx].Name] = roster[idx]
	}
	return newCoordinator(cr, fakeAgents{profiles: profiles, roster: roster}, &fakeWorktrees{clean: true},
		fakeSessions{list: []Session{lead}}, &fakeCloser{}, seededInto(seeded))
}

func posturedCoordinator(lead Session, creator *fakeCreator, closer *fakeCloser, postures *fakePostures, events *[]string) *Coordinator {
	c := newCoordinator(creator, fakeAgents{known: map[string]bool{"scripter": true}}, &fakeWorktrees{clean: true},
		fakeSessions{list: []Session{lead}}, closer, func(session, _ string, _ backlog.Handoff) bool {
			*events = append(*events, "seed:"+session)
			return true
		})
	set := postures.set
	postures.set = func(worker, mode string) error {
		*events = append(*events, "posture:"+worker+":"+mode)
		if set == nil {
			return nil
		}
		return set(worker, mode)
	}
	c.Postures = postures
	return c
}

func newPostureCoordinator(events *[]string, closer *fakeCloser, set func(string, string) error) *Coordinator {
	return posturedCoordinator(Session{Name: "lead", Project: "proj", Worktree: "/wt/lead"}, &fakeCreator{}, closer, &fakePostures{set: set}, events)
}

func newCappedPostureCoordinator(leadApprovals, standing string, creator *fakeCreator, events *[]string) *Coordinator {
	return posturedCoordinator(Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Approvals: leadApprovals}, creator, &fakeCloser{}, &fakePostures{standing: standing}, events)
}

func cancelledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func timedOut(err error) bool {
	_, found := errors.AsType[*seedTimedOutError](err)
	return found
}

func said(lang i18n.Language, err error) string {
	text, _ := clitext.NewMessages().ErrorText(lang, err)
	return text
}
