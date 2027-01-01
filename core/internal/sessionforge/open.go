package sessionforge

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const detachedBranch = "HEAD"

// Draft is the pull request a session asks for. An empty Base means the default branch of the origin.
type Draft struct {
	Title string
	Body  string
	Base  string
	Draft bool
}

// Open opens the pull request of the session name for the branch it has pushed, and records it.
func (d *Desk) Open(ctx context.Context, name string, draft Draft, delegate Delegate) (contractsforge.PullRequest, error) {
	if err := d.needs.Store.ReservePullRequest(name); err != nil {
		return contractsforge.PullRequest{}, refuse(err, Facts{Session: name})
	}
	defer d.needs.Store.ReleasePullRequest(name)
	sess, err := d.localSession(name)
	if err != nil {
		return contractsforge.PullRequest{}, err
	}
	if sess.PullRequest.Number != 0 {
		return contractsforge.PullRequest{}, refuse(forge.ErrPullRequestRecorded, Facts{Session: name, Number: sess.PullRequest.Number})
	}
	tree, err := d.workTree(sess)
	if err != nil {
		return contractsforge.PullRequest{}, err
	}
	err = d.awaitPreReview(ctx, sess, tree, draft.Base, delegate)
	if err != nil {
		return contractsforge.PullRequest{}, err
	}
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	opened, err := d.open(ctx, tree, draft)
	if err != nil {
		return contractsforge.PullRequest{}, err
	}
	number := opened.Ref.Number()
	if err := d.needs.Store.RecordPullRequest(name, forge.NewPullRequestRecord(number, opened)); err != nil {
		return contractsforge.PullRequest{}, refuseAfter(err, ErrOpenedUnrecorded, Facts{Session: name, Number: number, URL: opened.URL})
	}
	return opened, nil
}

func (d *Desk) open(ctx context.Context, tree workTree, draft Draft) (contractsforge.PullRequest, error) {
	repo, credentials, err := d.grantVerifiedOrigin(ctx, tree, contracts.EffectSend)
	if err != nil {
		return contractsforge.PullRequest{}, err
	}
	branch, err := tree.pushedBranch(ctx, repo, credentials)
	if err != nil {
		return contractsforge.PullRequest{}, err
	}
	base, err := tree.baseOr(ctx, draft.Base)
	if err != nil {
		return contractsforge.PullRequest{}, err
	}
	client, err := d.needs.Open(ctx, repo.Host(), credentials)
	if err != nil {
		return contractsforge.PullRequest{}, err
	}
	return client.OpenPullRequest(ctx, contractsforge.PullRequestDraft{Repo: repo, Head: branch, Base: base, Title: draft.Title, Body: draft.Body, Draft: draft.Draft})
}

func (w workTree) baseOr(ctx context.Context, asked string) (string, error) {
	if asked != "" {
		return asked, nil
	}
	return w.defaultBranch(ctx)
}

func (w workTree) head(ctx context.Context) (string, error) {
	head, err := w.git(ctx, w.dir, nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(head), nil
}

func (w workTree) pushedBranch(ctx context.Context, repo contractsforge.RepoRef, credentials contractsforge.Credentials) (string, error) {
	branch, detached, err := w.branch(ctx)
	if err != nil {
		return "", err
	}
	if detached {
		return "", refuse(ErrBranchUnpushed, Facts{Branch: detachedBranch})
	}
	env, err := forge.GitEnvironment(ctx, credentials, repo.Host())
	if err != nil {
		return "", err
	}
	pushed, err := w.pushed(ctx, branch, env)
	if err != nil {
		return "", err
	}
	if !pushed {
		return "", refuse(ErrBranchUnpushed, Facts{Branch: branch})
	}
	return branch, nil
}
