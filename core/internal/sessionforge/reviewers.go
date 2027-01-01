package sessionforge

import (
	"context"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

// Reviewers are the people who reviewed or are asked to review a pull request. Known is false when
// the forge does not serve them.
type Reviewers struct {
	Number int
	Known  bool
	Items  []contractsforge.PullRequestReviewer
}

// Reviewers reads the reviewers of the pull request of the session name.
func (d *Desk) Reviewers(ctx context.Context, name string) (Reviewers, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	subject, err := d.target(ctx, name, contracts.EffectRead)
	if err != nil {
		return Reviewers{}, err
	}
	lister, ok := subject.forge.(contractsforge.PullRequestReviewerLister)
	if !ok {
		return Reviewers{Number: subject.ref.Number()}, nil
	}
	reviewers, err := lister.PullRequestReviewers(ctx, subject.ref)
	if err != nil {
		return Reviewers{}, err
	}
	return Reviewers{Number: subject.ref.Number(), Known: true, Items: reviewers}, nil
}

func (d *Desk) observeReviewers(ctx context.Context, remote contractsforge.Forge, pull contractsforge.PullRequest, names ...string) {
	stale := d.staleReviewers(names, pull.Revision)
	if len(stale) == 0 {
		return
	}
	snapshot := d.readReviewers(ctx, remote, pull)
	for _, name := range stale {
		if err := d.needs.Store.RecordPullRequestReviewers(name, snapshot); err != nil {
			slog.Warn("session pull request reviewers not saved", "session", name, "err", err)
		}
	}
}

func (d *Desk) staleReviewers(names []string, revision contractsforge.Revision) []string {
	stale := make([]string, 0, len(names))
	for _, name := range names {
		if sess, ok := d.needs.Store.ForgeSession(name); ok && sess.Reviewers.CurrentFor(revision) {
			continue
		}
		stale = append(stale, name)
	}
	return stale
}

func (d *Desk) readReviewers(ctx context.Context, remote contractsforge.Forge, pull contractsforge.PullRequest) forge.PullRequestReviewers {
	unknown := forge.PullRequestReviewers{Revision: pull.Revision}
	lister, ok := remote.(contractsforge.PullRequestReviewerLister)
	if !ok {
		return unknown
	}
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	reviewers, err := lister.PullRequestReviewers(ctx, pull.Ref)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("session pull request reviewers not read", "err", err)
		}
		return unknown
	}
	return forge.PullRequestReviewers{Revision: pull.Revision, Known: true, Reviewers: recordedReviewers(reviewers)}
}

func recordedReviewers(reviewers []contractsforge.PullRequestReviewer) []forge.PullRequestReviewer {
	out := make([]forge.PullRequestReviewer, 0, len(reviewers))
	for _, reviewer := range reviewers {
		out = append(out, forge.PullRequestReviewer{Account: reviewer.Account(), State: reviewer.State(), Stale: reviewer.Stale()})
	}
	return out
}
