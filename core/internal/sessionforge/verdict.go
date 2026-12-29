package sessionforge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const (
	sideLeft  = "left"
	sideRight = "right"
)

var (
	// ErrReviewUnsupported refuses to review at a forge that does not take reviews.
	ErrReviewUnsupported = errors.New("forge does not take reviews")
	// ErrHeadUnrecorded refuses to review a pull request whose head the session does not record.
	ErrHeadUnrecorded = errors.New("head of the pull request is not recorded")
	// ErrMergeUnconfirmed refuses a merge that does not name the commit to merge.
	ErrMergeUnconfirmed = errors.New("merge does not name the head to merge")
	// ErrHeadChanged refuses a merge confirmed for a commit that is no longer the head.
	ErrHeadChanged = errors.New("head changed since the merge was confirmed")
)

// LineNote is a comment on one line of a diff, in the words of the caller. An empty Side means the
// right one.
type LineNote struct {
	Path string
	Line string
	Side string
	Body string
}

// PlacedNote is where a comment landed.
type PlacedNote struct {
	Number int
	Path   string
	Line   int
}

type reviewTarget struct {
	target

	reviewer contractsforge.Reviewer
}

func (d *Desk) reviewTarget(ctx context.Context, name string, effect contracts.Effect, check func(ref contractsforge.PullRequestRef) error) (reviewTarget, error) {
	sess, tree, err := d.recordedTree(name)
	if err != nil {
		return reviewTarget{}, err
	}
	repo, err := tree.verifiedOrigin(ctx)
	if err != nil {
		return reviewTarget{}, err
	}
	ref, err := contractsforge.NewPullRequestRef(repo, sess.PullRequest.Number)
	if err != nil {
		return reviewTarget{}, err
	}
	if check != nil {
		if refusal := check(ref); refusal != nil {
			return reviewTarget{}, refusal
		}
	}
	credentials, err := d.needs.Credentials(ctx, repo, effect)
	if err != nil {
		return reviewTarget{}, err
	}
	client, err := d.needs.Open(ctx, repo.Host(), credentials)
	if err != nil {
		return reviewTarget{}, err
	}
	reviewer, ok := client.(contractsforge.Reviewer)
	if !ok {
		return reviewTarget{}, ErrReviewUnsupported
	}
	return reviewTarget{
		target:   target{name: name, forge: client, ref: ref},
		reviewer: reviewer,
	}, nil
}

func (t reviewTarget) confirmHead(ctx context.Context, head contractsforge.CommitSHA) (contractsforge.PullRequest, error) {
	live, err := t.forge.PullRequest(ctx, t.ref, contractsforge.Revision(""))
	if err != nil {
		return contractsforge.PullRequest{}, err
	}
	if live.HeadSHA.String() != head.String() {
		cause := fmt.Errorf("%w: %w", ErrHeadChanged, contractsforge.ErrHeadMoved)
		return contractsforge.PullRequest{}, refuse(cause, Facts{Number: t.ref.Number(), Head: head.String(), Live: live.HeadSHA.String()})
	}
	return live, nil
}

func confirmedHead(name, confirmed string) (contractsforge.CommitSHA, error) {
	head, err := contractsforge.ParseCommitSHA(strings.TrimSpace(confirmed))
	if err != nil {
		return contractsforge.CommitSHA{}, refuse(ErrMergeUnconfirmed, Facts{Session: name})
	}
	return head, nil
}

func (t reviewTarget) refused(head string, err error) error {
	if err == nil {
		return nil
	}
	return refuse(err, Facts{Number: t.ref.Number(), Head: head})
}

// Ready takes the pull request of the session name out of its draft state, and returns its number.
func (d *Desk) Ready(ctx context.Context, name string) (int, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	subject, err := d.reviewTarget(ctx, name, contracts.EffectWrite, nil)
	if err != nil {
		return 0, err
	}
	return subject.ref.Number(), subject.refused("", subject.reviewer.MarkReadyForReview(ctx, subject.ref))
}

// Resolve closes a review thread of the pull request of the session name, and returns the number
// of that pull request.
func (d *Desk) Resolve(ctx context.Context, name, threadID string) (int, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	identifier := strings.TrimSpace(threadID)
	if identifier == "" {
		return 0, contractsforge.ErrInvalidRef
	}
	subject, err := d.reviewTarget(ctx, name, contracts.EffectWrite, nil)
	if err != nil {
		return 0, err
	}
	thread, err := contractsforge.NewThreadRef(subject.ref, identifier)
	if err != nil {
		return 0, subject.refused("", err)
	}
	return subject.ref.Number(), subject.refused("", subject.reviewer.ResolveThread(ctx, thread))
}

// CommentLine comments a line of the pull request of the session name, at the head it records.
func (d *Desk) CommentLine(ctx context.Context, name string, note LineNote) (PlacedNote, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	side, line, err := note.position()
	if err != nil {
		return PlacedNote{}, err
	}
	head, err := d.recordedHead(name)
	if err != nil {
		return PlacedNote{}, err
	}
	var comment contractsforge.LineComment
	subject, err := d.reviewTarget(ctx, name, contracts.EffectWrite, func(ref contractsforge.PullRequestRef) error {
		var refusal error
		comment, refusal = contractsforge.NewLineComment(ref, head, note.Path, line, side, strings.TrimSpace(note.Body))
		return lineRefusal(refusal, note.Path, line)
	})
	if err != nil {
		return PlacedNote{}, err
	}
	if err := subject.reviewer.CommentOnLine(ctx, comment); err != nil {
		return PlacedNote{}, subject.refused(head.String(), err)
	}
	return PlacedNote{Number: subject.ref.Number(), Path: note.Path, Line: line}, nil
}

func (d *Desk) recordedHead(name string) (contractsforge.CommitSHA, error) {
	sess, err := d.session(name)
	if err != nil {
		return contractsforge.CommitSHA{}, err
	}
	if sess.PullRequest.Number == 0 {
		return contractsforge.CommitSHA{}, refuse(ErrNoPullRequest, Facts{Session: name})
	}
	return parseHead(sess.PullRequest.Number, sess.PullRequest.HeadSHA)
}

func parseHead(number int, raw string) (contractsforge.CommitSHA, error) {
	head, err := contractsforge.ParseCommitSHA(raw)
	if err != nil {
		return contractsforge.CommitSHA{}, refuse(ErrHeadUnrecorded, Facts{Number: number})
	}
	return head, nil
}

func (n LineNote) position() (contractsforge.DiffSide, int, error) {
	side, err := diffSide(n.Side)
	if err != nil {
		return 0, 0, refuse(err, Facts{Value: n.Side})
	}
	line, err := strconv.Atoi(strings.TrimSpace(n.Line))
	if err != nil {
		return 0, 0, refuse(contractsforge.ErrInvalidDiffLine, Facts{Value: n.Line})
	}
	return side, line, nil
}

func diffSide(raw string) (contractsforge.DiffSide, error) {
	switch raw {
	case "", sideRight:
		return contractsforge.DiffSideRight, nil
	case sideLeft:
		return contractsforge.DiffSideLeft, nil
	}
	return 0, contractsforge.ErrInvalidDiffSide
}

func lineRefusal(err error, path string, line int) error {
	switch {
	case errors.Is(err, contractsforge.ErrInvalidDiffPath):
		return refuse(err, Facts{Value: path})
	case errors.Is(err, contractsforge.ErrInvalidDiffLine):
		return refuse(err, Facts{Value: strconv.Itoa(line)})
	}
	return err
}

// Submit gives the verdict on the pull request of the session name at the head confirmed.
func (d *Desk) Submit(ctx context.Context, name string, verdict contractsforge.ReviewVerdict, text, confirmed string) (int, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	body := strings.TrimSpace(text)
	if verdict == contractsforge.ReviewVerdictRequestChanges && body == "" {
		return 0, d.blankReview(name)
	}
	head, err := confirmedHead(name, confirmed)
	if err != nil {
		return 0, err
	}
	subject, err := d.reviewTarget(ctx, name, contracts.EffectSend, nil)
	if err != nil {
		return 0, err
	}
	if _, err = subject.confirmHead(ctx, head); err != nil {
		return 0, err
	}
	review, err := contractsforge.NewReviewSubmission(subject.ref, head, verdict, body)
	if err != nil {
		return 0, subject.refused(head.String(), err)
	}
	return subject.ref.Number(), subject.refused(head.String(), subject.reviewer.SubmitReview(ctx, review))
}

func (d *Desk) blankReview(name string) error {
	sess, err := d.session(name)
	if err != nil {
		return err
	}
	if sess.PullRequest.Number == 0 {
		return refuse(ErrNoPullRequest, Facts{Session: name})
	}
	return refuse(contractsforge.ErrReviewBodyRequired, Facts{Number: sess.PullRequest.Number})
}

// Merge merges the pull request of the session name at the commit confirmed, which must still be
// its head, and returns the number of that pull request.
func (d *Desk) Merge(ctx context.Context, name, confirmed string) (int, error) {
	head, err := confirmedHead(name, confirmed)
	if err != nil {
		return 0, err
	}
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	subject, err := d.reviewTarget(ctx, name, contracts.EffectAdmin, nil)
	if err != nil {
		return 0, err
	}
	live, err := subject.confirmHead(ctx, head)
	if err != nil {
		return 0, err
	}
	number := subject.ref.Number()
	merge, err := contractsforge.NewPullRequestMerge(subject.ref, contractsforge.MergeMethodMerge, head)
	if err != nil {
		return 0, subject.refused(head.String(), err)
	}
	if err := subject.reviewer.MergeAtHead(ctx, merge); err != nil {
		return 0, subject.refused(head.String(), err)
	}
	merged := forge.NewPullRequestRecord(number, live)
	merged.State = contracts.PullRequestMerged
	if err := d.record(name, merged); err != nil {
		slog.Warn("merged pull request not recorded, the watcher will correct it", "session", name, "number", number, "err", err)
	}
	return number, nil
}
