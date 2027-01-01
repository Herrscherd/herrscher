package sessionforge

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

// TurnReviews starts the default reviewer after the turns of the sessions, in the background. A start is bounded by
// the spawn limit, and Stop cancels the starts still running and waits for them.
type TurnReviews struct {
	desk     *Desk
	log      *slog.Logger
	stop     chan struct{}
	active   sync.WaitGroup
	mu       sync.Mutex
	stopping bool
	delegate Delegate
}

// NewTurnReviews returns the reviews that follow the turns of the sessions of desk.
func NewTurnReviews(desk *Desk, log *slog.Logger) *TurnReviews {
	return &TurnReviews{desk: desk, log: log, stop: make(chan struct{})}
}

// Bind sets the delegate that starts the reviewers. Until it is set, no review starts.
func (r *TurnReviews) Bind(delegate Delegate) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.delegate = delegate
}

// AtTurnEnd starts the review of the session name after one of its turns, without waiting for it. fromSession tells
// that another session started the turn.
func (r *TurnReviews) AtTurnEnd(name string, fromSession bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping {
		return
	}
	r.active.Add(1)
	go r.run(name, fromSession)
}

// Stop starts no review any more and cancels the running ones. The returned channel closes once they are over.
func (r *TurnReviews) Stop() <-chan struct{} {
	r.mu.Lock()
	if !r.stopping {
		r.stopping = true
		close(r.stop)
	}
	r.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.active.Wait()
	}()
	return done
}

func (r *TurnReviews) run(name string, fromSession bool) {
	defer r.active.Done()
	r.mu.Lock()
	delegate := r.delegate
	r.mu.Unlock()
	if delegate == nil {
		r.log.Warn("turn review not started, no delegate is bound", "session", name)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.desk.needs.SpawnLimit)
	defer cancel()
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	if err := r.desk.ReviewAfterTurn(ctx, name, fromSession, delegate); err != nil {
		r.log.Warn("turn review not started", "session", name, "err", err)
	}
}

// ReviewAfterTurn starts the default reviewer on the head of a session after one of its turns, when the duo asks for
// it. Nothing starts when another session started the turn, which would have the reviewer answer itself forever.
// Nothing starts either for a session without its own worktree, with uncommitted changes, with no commit ahead of the
// base, or whose head was already reviewed.
func (d *Desk) ReviewAfterTurn(ctx context.Context, name string, fromSession bool, delegate Delegate) error {
	duo := d.needs.Duo()
	if !duo.AfterTurn || fromSession {
		return nil
	}
	d.reviewStarts.Lock()
	defer d.reviewStarts.Unlock()
	sess, err := d.session(name)
	if err != nil {
		return err
	}
	if sess.Remote || !sess.Isolated || !reviewerFits(sess, duo) || sess.AgentReview.Running() {
		return nil
	}
	tree, err := d.workTree(sess)
	if err != nil {
		return err
	}
	return d.startTurnReview(ctx, sess, tree, duo.Reviewer, delegate)
}

func (d *Desk) startTurnReview(ctx context.Context, sess Session, tree workTree, reviewer string, delegate Delegate) error {
	head, err := tree.head(ctx)
	if err != nil {
		return err
	}
	if sess.AgentReview != nil && sess.AgentReview.Commit == head {
		return nil
	}
	base, err := tree.baseOr(ctx, "")
	if err != nil {
		return err
	}
	ahead, err := tree.aheadOf(ctx, base)
	if err != nil || ahead == 0 {
		return err
	}
	dirty, err := tree.dirty(ctx)
	if err != nil || dirty {
		return err
	}
	brief, err := d.needs.Messages.Text(d.needs.Language(sess.Name), clitext.SessionTurnReviewBrief, clitext.Params{
		clitext.ParamName: termpaint.Escape(sess.Name).String(),
		clitext.ParamBase: termpaint.Escape(base).String(),
		clitext.ParamHead: head,
	})
	if err != nil {
		return err
	}
	review := forge.AgentReview{PullRequest: sess.PullRequest.Number, Agent: reviewer, Commit: head, State: forge.AgentReviewRunning}
	_, err = d.startReview(ctx, sess.Name, brief, review, delegate)
	return err
}

func (w workTree) aheadOf(ctx context.Context, base string) (int, error) {
	out, err := w.git(ctx, w.dir, nil, "rev-list", "--count", checkout.OriginRemote+"/"+base+"..HEAD")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

func (w workTree) dirty(ctx context.Context) (bool, error) {
	out, err := w.git(ctx, w.dir, nil, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}
