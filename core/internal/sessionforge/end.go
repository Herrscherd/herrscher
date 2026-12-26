package sessionforge

import (
	"context"
	"errors"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

var (
	// ErrNothingToEnd refuses to end a session that has no pull request.
	ErrNothingToEnd = errors.New("session has no pull request to end with")
	// ErrStillOpen refuses to end a session whose pull request is open.
	ErrStillOpen = errors.New("pull request is still open")
	// ErrDetached refuses to end a session whose work directory is on no branch.
	ErrDetached = errors.New("work directory is on no branch")
	// ErrUncommitted refuses to end a session with changes that are not committed.
	ErrUncommitted = errors.New("work directory has uncommitted changes")
	// ErrCommitsUnpushed refuses to end a session with commits that no remote has.
	ErrCommitsUnpushed = errors.New("branch has unpushed commits")
	// ErrNothingToRetire tells that no merged pull request is recorded for a session.
	ErrNothingToRetire = errors.New("session has no merged pull request")
)

// BranchFate is what became of a branch when its session ended.
type BranchFate int

const (
	// BranchKept is a branch left where it was.
	BranchKept BranchFate = iota
	// BranchDeleted is a branch that is gone.
	BranchDeleted
	// BranchNotDeleted is a branch whose deletion failed.
	BranchNotDeleted
	// BranchUnverified is a branch kept because its merge could not be checked.
	BranchUnverified
	// BranchCheckedOut is a branch kept because a work directory uses it.
	BranchCheckedOut
)

// Ended tells how a session ended: what became of its branch here and at the origin. RemoteCause is
// why the remote branch was not deleted, CheckedOutAt the directory that uses the local one.
type Ended struct {
	Branch       string
	Remote       BranchFate
	RemoteCause  error
	Local        BranchFate
	CheckedOutAt string
}

type ending struct {
	record     forge.PullRequestRecord
	branch     string
	head       string
	repository workTree
	env        []string
	headMerged bool
}

// End closes the session name with closeSession once its pull request has ended and nothing would
// be lost, then deletes the branch that the pull request merged.
func (d *Desk) End(ctx context.Context, name string, closeSession func(ctx context.Context, name string) error) (Ended, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	plan, err := d.planEnd(ctx, name)
	if err != nil {
		return Ended{}, err
	}
	if err := closeSession(ctx, name); err != nil {
		return Ended{}, err
	}
	return plan.cleanUp(ctx), nil
}

// Retirement is the deletion of the branches of a session whose pull request merged, planned while its work directory
// still exists so that Run can delete them once the directory is gone.
type Retirement struct {
	plan ending
}

// PlanRetirement plans the deletion of the branches of session name once its pull request merged. It returns
// ErrNothingToRetire when no merged pull request is recorded for the session, and refuses as End does when a commit or a change could be lost.
func (d *Desk) PlanRetirement(ctx context.Context, name string) (*Retirement, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	sess, known := d.needs.Store.ForgeSession(name)
	if !known || sess.PullRequest.State != contracts.PullRequestMerged {
		return nil, ErrNothingToRetire
	}
	plan, err := d.planEnd(ctx, name)
	if err != nil {
		return nil, err
	}
	return &Retirement{plan: plan}, nil
}

// Run deletes the planned branches and tells what became of them.
func (r *Retirement) Run(ctx context.Context) Ended {
	return r.plan.cleanUp(ctx)
}

func (d *Desk) planEnd(ctx context.Context, name string) (ending, error) {
	sess, err := d.localSession(name)
	if err != nil {
		return ending{}, err
	}
	record := sess.PullRequest
	if record.Number == 0 {
		return ending{}, refuse(ErrNothingToEnd, Facts{Session: name})
	}
	if !record.Ended() {
		return ending{}, refuse(ErrStillOpen, Facts{Session: name, Number: record.Number})
	}
	tree, err := d.workTree(sess)
	if err != nil {
		return ending{}, err
	}
	branch, detached, err := tree.branch(ctx)
	if err != nil {
		return ending{}, err
	}
	if detached {
		return ending{}, refuse(ErrDetached, Facts{Session: name})
	}
	repo, credentials, err := d.grantVerifiedOrigin(ctx, tree, contracts.EffectWrite)
	if err != nil {
		return ending{}, err
	}
	plan, err := tree.savedEnding(ctx, name, branch, record)
	if err != nil {
		return ending{}, err
	}
	plan.env, err = forge.GitEnvironment(ctx, credentials, repo.Host())
	return plan, err
}

func (w workTree) savedEnding(ctx context.Context, name, branch string, record forge.PullRequestRecord) (ending, error) {
	head, err := w.git(ctx, w.dir, nil, "rev-parse", "HEAD")
	if err != nil {
		return ending{}, err
	}
	headMerged := record.State == contracts.PullRequestMerged && head == record.HeadSHA
	if refusal := w.refuseUnsaved(ctx, name, branch, headMerged); refusal != nil {
		return ending{}, refusal
	}
	common, err := w.git(ctx, w.dir, nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return ending{}, err
	}
	return ending{record: record, branch: branch, head: head, repository: workTree{git: w.git, dir: common}, headMerged: headMerged}, nil
}

func (w workTree) refuseUnsaved(ctx context.Context, name, branch string, headOnForge bool) error {
	status, err := w.git(ctx, w.dir, nil, "status", "--porcelain")
	if err != nil {
		return err
	}
	if status != "" {
		return refuse(ErrUncommitted, Facts{Session: name})
	}
	if headOnForge {
		return nil
	}
	unpushed, err := w.git(ctx, w.dir, nil, "rev-list", "--count", "HEAD", "--not", "--remotes")
	if err != nil {
		return err
	}
	if unpushed != "0" {
		return refuse(ErrCommitsUnpushed, Facts{Branch: branch})
	}
	return nil
}

func (e ending) cleanUp(ctx context.Context) Ended {
	ended := Ended{Branch: e.branch}
	if e.record.State == contracts.PullRequestMerged {
		ended.Remote = BranchDeleted
		if err := e.deleteRemoteBranch(ctx); err != nil {
			ended.Remote, ended.RemoteCause = BranchNotDeleted, err
		}
	}
	ended.Local, ended.CheckedOutAt = e.deleteLocalBranch(ctx)
	return ended
}

func (e ending) deleteRemoteBranch(ctx context.Context) error {
	listed, err := e.run(ctx, e.env, "ls-remote", "--heads", checkout.OriginRemote, e.branchRef())
	if err != nil || listed == "" {
		return err
	}
	_, err = e.run(ctx, e.env, "push", "--quiet", checkout.OriginRemote, "--delete", e.branch)
	return err
}

func (e ending) deleteLocalBranch(ctx context.Context) (BranchFate, string) {
	listed, err := e.run(ctx, nil, "worktree", "list", "--porcelain")
	if err != nil {
		return BranchUnverified, ""
	}
	if path, found := worktreeOf(listed, e.branchRef()); found {
		return BranchCheckedOut, path
	}
	return e.deleteFreeBranch(ctx), ""
}

func (e ending) deleteFreeBranch(ctx context.Context) BranchFate {
	if e.headMerged && e.forgeHoldsHead(ctx) {
		if _, err := e.run(ctx, nil, "update-ref", "-d", e.branchRef(), e.head); err != nil {
			return BranchUnverified
		}
		return BranchDeleted
	}
	if _, err := e.run(ctx, nil, "branch", "-d", e.branch); err != nil {
		if e.headMerged {
			return BranchUnverified
		}
		return BranchKept
	}
	return BranchDeleted
}

func (e ending) forgeHoldsHead(ctx context.Context) bool {
	ref := "refs/pull/" + strconv.Itoa(e.record.Number) + "/head"
	listed, err := e.run(ctx, e.env, "ls-remote", checkout.OriginRemote, ref)
	if err != nil {
		return false
	}
	sha, listedRef, found := strings.Cut(listed, "\t")
	return found && sha == e.head && listedRef == ref
}

func (e ending) branchRef() string { return "refs/heads/" + e.branch }

func (e ending) run(ctx context.Context, env []string, args ...string) (string, error) {
	return e.repository.git(ctx, e.repository.dir, env, args...)
}

func worktreeOf(porcelain, ref string) (string, bool) {
	path := ""
	for line := range strings.SplitSeq(porcelain, "\n") {
		if rest, ok := strings.CutPrefix(line, "worktree "); ok {
			path = rest
			continue
		}
		if line == "branch "+ref {
			return path, true
		}
	}
	return "", false
}
