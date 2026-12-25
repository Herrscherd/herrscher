package sessionforge

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

// Status is the pull request of a session as the forge lately answered it. Unrecorded tells that
// the session could not record it.
type Status struct {
	Number     int
	Pull       contracts.PullRequest
	Unrecorded bool
	Review     *forge.AgentReview
}

// Checks are the checks of the head of a pull request.
type Checks struct {
	Number int
	Items  []contracts.Check
}

// Threads are the review threads of a pull request, the unresolved ones first.
type Threads struct {
	Number int
	Viewer string
	Items  []contracts.ReviewThread
}

// Commits is one page of the commits of a pull request.
type Commits struct {
	Number int
	Page   contracts.Page[contracts.PullRequestCommit]
}

// Status reads the pull request of the session name, from the forge unless it was read lately.
func (d *Desk) Status(ctx context.Context, name string) (Status, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	status, err := d.readStatus(ctx, name)
	return status, slowForge(ctx, err)
}

func (d *Desk) readStatus(ctx context.Context, name string) (Status, error) {
	subject, err := d.target(ctx, name, contracts.EffectRead)
	if err != nil {
		return Status{}, err
	}
	pull, unrecorded, err := d.lately(ctx, subject)
	if err != nil {
		return Status{}, err
	}
	sess, err := d.session(name)
	if err != nil {
		return Status{}, err
	}
	return Status{Number: subject.ref.Number(), Pull: pull, Unrecorded: unrecorded, Review: sess.PullRequest.Review}, nil
}

func (d *Desk) lately(ctx context.Context, subject target) (contracts.PullRequest, bool, error) {
	if pull, ok := d.sightings.fresh(subject.name, subject.ref); ok {
		return pull, false, nil
	}
	return d.refresh(ctx, subject)
}

func (d *Desk) refresh(ctx context.Context, subject target) (contracts.PullRequest, bool, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	release, err := d.refreshes.acquire(ctx, subject.name)
	if err != nil {
		return contracts.PullRequest{}, false, err
	}
	defer release()
	pull, err := subject.forge.PullRequest(ctx, subject.ref, contracts.Revision(""))
	if err != nil {
		return contracts.PullRequest{}, false, err
	}
	if err := d.record(subject.name, forge.NewPullRequestRecord(subject.ref.Number(), pull)); err != nil {
		slog.Warn("session pull request state not saved", "session", subject.name, "err", err)
		return pull, true, nil
	}
	d.observeReviewers(ctx, subject.forge, pull, subject.name)
	return pull, false, nil
}

// Shown is what the session name records of its pull request, with the reviewers recorded for it
// and the login of the connected account, which is empty when the forge does not tell it.
type Shown struct {
	Record    forge.PullRequestRecord
	Reviewers forge.PullRequestReviewers
	Viewer    string
}

// Show returns what the session name records of its pull request, with the connected account asked
// of the forge once per host. A record without a number tells that there is none.
func (d *Desk) Show(ctx context.Context, name string) (Shown, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	shown, err := d.readShown(ctx, name)
	return shown, slowForge(ctx, err)
}

func (d *Desk) readShown(ctx context.Context, name string) (Shown, error) {
	sess, err := d.session(name)
	if err != nil || sess.PullRequest.Number == 0 {
		return Shown{}, err
	}
	tree, err := d.workTree(sess)
	if err != nil {
		return Shown{}, err
	}
	if _, _, err := d.grantVerifiedOrigin(ctx, tree, contracts.EffectRead); err != nil {
		return Shown{}, err
	}
	viewer, err := newViewers(d.needs.Viewer).ofPull(ctx, sess.PullRequest.URL)
	if err != nil {
		return Shown{}, err
	}
	return Shown{Record: sess.PullRequest, Reviewers: sess.Reviewers, Viewer: viewer}, nil
}

// Checks reads the checks of the pull request of the session name.
func (d *Desk) Checks(ctx context.Context, name string) (Checks, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	subject, err := d.target(ctx, name, contracts.EffectRead)
	if err != nil {
		return Checks{}, err
	}
	pull, err := subject.forge.PullRequest(ctx, subject.ref, contracts.Revision(""))
	if err != nil {
		return Checks{}, err
	}
	checks, err := forge.CollectPages(ctx, func(ctx context.Context, page contracts.PageRequest) (contracts.Page[contracts.Check], error) {
		return subject.forge.Checks(ctx, subject.ref.Repo(), pull.HeadSHA, page)
	})
	if err != nil {
		return Checks{}, err
	}
	return Checks{Number: subject.ref.Number(), Items: checks}, nil
}

// Threads reads the review threads of the pull request of the session name.
func (d *Desk) Threads(ctx context.Context, name string) (Threads, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	subject, err := d.target(ctx, name, contracts.EffectRead)
	if err != nil {
		return Threads{}, err
	}
	connection, err := subject.forge.Connection(ctx)
	if err != nil {
		return Threads{}, err
	}
	threads, err := forge.CollectPages(ctx, func(ctx context.Context, page contracts.PageRequest) (contracts.Page[contracts.ReviewThread], error) {
		return subject.forge.ReviewThreads(ctx, subject.ref, page)
	})
	if err != nil {
		return Threads{}, err
	}
	slices.SortStableFunc(threads, unresolvedFirst)
	return Threads{Number: subject.ref.Number(), Viewer: connection.Login, Items: threads}, nil
}

func unresolvedFirst(left, right contracts.ReviewThread) int {
	return cmp.Compare(resolvedRank(left.Resolved), resolvedRank(right.Resolved))
}

func resolvedRank(resolved bool) int {
	if resolved {
		return 1
	}
	return 0
}

// Commits reads one page of the commits of the pull request of the session name. An empty limit
// leaves the size of the page to the forge.
func (d *Desk) Commits(ctx context.Context, name string, cursor contracts.PageCursor, limit string) (Commits, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	subject, err := d.target(ctx, name, contracts.EffectRead)
	if err != nil {
		return Commits{}, err
	}
	lister, ok := subject.forge.(contracts.PullRequestCommitLister)
	if !ok {
		return Commits{}, ErrCommitsUnsupported
	}
	size, err := pageLimit(limit)
	if err != nil {
		return Commits{}, err
	}
	page, err := lister.PullRequestCommits(ctx, subject.ref, contracts.PageRequest{Cursor: cursor, Limit: size})
	if err != nil {
		return Commits{}, err
	}
	return Commits{Number: subject.ref.Number(), Page: page}, nil
}

func pageLimit(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	limit, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, contracts.ErrInvalidPageLimit
	}
	return limit, nil
}
