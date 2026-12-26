// Package coordination runs the exchanges between a session and the ones it spawns: a lead delegates a task to workers, seals
// the number it expects, receives their reports and merges their branches. It holds the join of each cohort in memory, and it
// reaches the sessions, the agents and the worktrees through ports.
package coordination

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

// Session is what the coordinator reads of a recorded session. Language is the one its person speaks.
type Session struct {
	Name        string
	Incarnation string
	Parent      string
	Project     string
	Vendor      string
	Cmd         string
	Worktree    string
	Approvals   string
	Language    i18n.Language
}

// Worker is the session a coordination creates. An empty Vendor or Model leaves the choice to the agent.
type Worker struct {
	Name    string
	Project string
	Cmd     string
	Agent   string
	Base    string
	Parent  string
	Vendor  string
	Model   string
}

// Agent is what the coordinator reads of an agent. Roles maps each role a worker may take to its model, and RolesErr says why
// they could not be read.
type Agent struct {
	Name     string
	Backend  string
	Cmd      string
	Tags     []string
	Roles    map[string]string
	RolesErr error
}

// Sessions lists the recorded sessions, creates the workers, drops the ones that could not start and marks the ones whose task is
// done.
type Sessions interface {
	All() []Session
	Create(ctx context.Context, worker Worker) error
	Abandon(ctx context.Context, name string) error
	MarkDone(name string)
}

// Agents reads the agents a task can be given to.
type Agents interface {
	Get(name string) (Agent, bool)
	List() ([]Agent, error)
}

// MergeOutcome says how the merge of a branch ended.
type MergeOutcome int

// The ways a merge ends. A conflict leaves the branch of the lead as it was.
const (
	MergeApplied MergeOutcome = iota
	MergeUpToDate
	MergeConflict
)

// Merge is the end of a merge, with the files that conflict when it was refused for them.
type Merge struct {
	Outcome   MergeOutcome
	Conflicts []string
}

// Worktrees answers about the worktrees of the sessions and merges their branches. Branch names the branch a session is
// created on, and SessionBranch reads the one a worktree is on.
type Worktrees interface {
	IsClean(ctx context.Context, path string) (bool, error)
	Branch(session string) string
	BranchExists(ctx context.Context, path, branch string) (bool, error)
	SessionBranch(ctx context.Context, path string) (string, error)
	Merge(ctx context.Context, leadPath, branch string) (Merge, error)
}

// Postures rules the approval mode of a worker. Grant turns what was requested into the mode to set, empty when the standing
// one serves. Allow checks it again against the lead once the worker exists, Check tells whether the backend of the worker can
// hold it, and Set puts it on the worker.
type Postures interface {
	Grant(leadMode, requested string) (string, error)
	Allow(leadMode, granted string) error
	Check(worker, vendor, mode string) error
	Set(ctx context.Context, worker, mode string) error
}

// Inbox delivers a message to a live session. SeedAttempt reports whether it was taken, and RefuseSeed settles one that never was.
type Inbox interface {
	SeedAttempt(session, text string, handoff backlog.Handoff) bool
	RefuseSeed(session, text string, handoff backlog.Handoff)
}

// Needs is what the coordinator asks of its host.
type Needs struct {
	Messages  *clitext.Messages
	Sessions  Sessions
	Agents    Agents
	Worktrees Worktrees
	Postures  Postures
	Inbox     Inbox
}

// Coordinator runs the exchanges between the leads and their workers.
type Coordinator struct {
	Needs

	cohorts *cohorts
	merging gate
}

var _ contracts.Coordinator = (*Coordinator)(nil)

// New returns a coordinator that knows no cohort yet.
func New(needs Needs) *Coordinator {
	return &Coordinator{Needs: needs, cohorts: newCohorts(), merging: newGate()}
}

// Forget drops what is held about a session that is gone.
func (c *Coordinator) Forget(name string) {
	c.cohorts.forget(name)
}

func (c *Coordinator) failure(cause error, key clitext.Key) error {
	return c.Messages.CausedFailure(i18n.English, cause, key, nil)
}

func (c *Coordinator) find(name string) (Session, bool) {
	return named(c.Sessions.All(), name)
}

func named(sessions []Session, name string) (Session, bool) {
	for idx := range sessions {
		if sessions[idx].Name == name {
			return sessions[idx], true
		}
	}
	return Session{}, false
}

func (c *Coordinator) branchOf(ctx context.Context, session Session) (string, error) {
	if session.Worktree == "" {
		return c.Worktrees.Branch(session.Name), nil
	}
	return c.Worktrees.SessionBranch(ctx, session.Worktree)
}

type operation struct {
	wrap    clitext.Key
	refused clitext.Key
}

func (c *Coordinator) requireCommitted(ctx context.Context, session Session, role string, asked operation) error {
	clean, err := c.Worktrees.IsClean(ctx, session.Worktree)
	if err != nil {
		return c.failure(err, asked.wrap)
	}
	if !clean {
		return c.failure(&uncommittedError{Role: role, Name: session.Name}, asked.refused)
	}
	return nil
}
