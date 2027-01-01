// Package sessionforge holds what a session does at the forge: it opens its pull request, follows
// and reviews it, ends with it, and works on the issues of its repository.
package sessionforge

import (
	"context"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
)

// Session is what a session records about its work at the forge. AgentReview is the last review it
// asked an agent for, which PullRequest also carries when it is about that pull request. Both are
// settled: a review whose reviewer is gone reads as failed.
type Session struct {
	Name        string
	Host        string
	Remote      bool
	Isolated    bool
	Archived    bool
	Dir         string
	PullRequest forge.PullRequestRecord
	Reviewers   forge.PullRequestReviewers
	AgentReview *forge.AgentReview
	Agent       string
	Delegated   bool
}

// Store keeps what each session records about the forge.
type Store interface {
	ForgeSession(name string) (Session, bool)
	ForgeSessions() []Session

	ReservePullRequest(name string) error
	ReleasePullRequest(name string)
	RecordPullRequest(name string, record forge.PullRequestRecord) error
	RefreshPullRequest(name string, record forge.PullRequestRecord) error
	RecordPullRequestReviewers(name string, reviewers forge.PullRequestReviewers) error
	ClaimPullRequestEnd(name string) (bool, error)

	SessionIncarnation(name string) string
	SetAgentReview(name string, review *forge.AgentReview) error
	FinishAgentReview(name, reviewer, incarnation, commit string, verdict forge.AgentReviewState, summary string, axes []forge.AxisRemarks, decidedAt time.Time) (bool, error)
	FailAgentReviewOf(name string, started forge.AgentReview) (bool, error)

	ClaimIssue(repo string, number int, session string) (bool, error)
	IssueClaims() []forge.IssueClaim
	SetIssueTasks(repo string, number, checked, total int) error
}

// Announcer tells the people who follow a session about it. It is ready once somebody can listen.
type Announcer interface {
	Ready() bool
	Announce(session string, notice contracts.Notice)
}

// Delegate starts a session of an agent on a task for another session, and returns its name. It
// calls beforeSeed with that name before the task is given.
type Delegate func(ctx context.Context, request gateway.DelegateRequest, beforeSeed func(reviewer string) error) (string, error)

// Needs is what a desk works with. Limit bounds one exchange with the forge, AccountLimit all the
// reads of the connected account of one command together, SpawnLimit the start of a reviewer.
// Reviews may be nil: replies are then published without being expected, and nobody reads the
// review comments.
type Needs struct {
	Messages     *clitext.Messages
	Language     func(session string) i18n.Language
	Store        Store
	Credentials  func(ctx context.Context, repo contractsforge.RepoRef, effect contracts.Effect) (contractsforge.Credentials, error)
	Open         func(ctx context.Context, host contracts.ForgeHost, credentials contractsforge.Credentials) (contractsforge.Forge, error)
	Git          checkout.Runner
	Clock        prwatch.Clock
	Limit        time.Duration
	AccountLimit time.Duration
	SpawnLimit   time.Duration
	Reviews      *reviewloop.Loop
	Announcer    Announcer
	Duo          func() Duo
}

// Desk serves the work of the sessions at the forge.
type Desk struct {
	needs        Needs
	refreshes    *sessionLocks
	sightings    *sightings
	ends         heldEnds
	reviewStarts sync.Mutex
}

// NewDesk returns a desk that works with needs.
func NewDesk(needs Needs) *Desk {
	return &Desk{needs: needs, refreshes: newSessionLocks(), sightings: newSightings(needs.Clock)}
}

type target struct {
	name  string
	forge contractsforge.Forge
	ref   contractsforge.PullRequestRef
}

func (d *Desk) bounded(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, d.needs.Limit)
}

func (d *Desk) session(name string) (Session, error) {
	sess, ok := d.needs.Store.ForgeSession(name)
	if !ok {
		return Session{}, &UnknownSessionError{Session: name}
	}
	return sess, nil
}

func (d *Desk) localSession(name string) (Session, error) {
	sess, err := d.session(name)
	if err != nil {
		return Session{}, err
	}
	if sess.Remote {
		return Session{}, refuse(ErrRemote, Facts{Session: name})
	}
	return sess, nil
}

func (d *Desk) workTree(sess Session) (workTree, error) {
	if sess.Dir == "" {
		return workTree{}, refuse(ErrNoDir, Facts{Session: sess.Name})
	}
	return workTree{git: d.needs.Git, dir: sess.Dir}, nil
}

func (d *Desk) grantVerifiedOrigin(ctx context.Context, tree workTree, effect contracts.Effect) (contractsforge.RepoRef, contractsforge.Credentials, error) {
	repo, err := tree.verifiedOrigin(ctx)
	if err != nil {
		return contractsforge.RepoRef{}, nil, err
	}
	credentials, err := d.needs.Credentials(ctx, repo, effect)
	return repo, credentials, err
}

func (d *Desk) recordedTree(name string) (Session, workTree, error) {
	sess, err := d.localSession(name)
	if err != nil {
		return Session{}, workTree{}, err
	}
	if sess.PullRequest.Number == 0 {
		return Session{}, workTree{}, refuse(ErrNoPullRequest, Facts{Session: name})
	}
	tree, err := d.workTree(sess)
	return sess, tree, err
}

func (d *Desk) target(ctx context.Context, name string, effect contracts.Effect) (target, error) {
	sess, tree, err := d.recordedTree(name)
	if err != nil {
		return target{}, err
	}
	repo, credentials, err := d.grantVerifiedOrigin(ctx, tree, effect)
	if err != nil {
		return target{}, err
	}
	ref, err := contractsforge.NewPullRequestRef(repo, sess.PullRequest.Number)
	if err != nil {
		return target{}, err
	}
	client, err := d.needs.Open(ctx, repo.Host(), credentials)
	if err != nil {
		return target{}, err
	}
	return target{name: name, forge: client, ref: ref}, nil
}
