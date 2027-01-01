package sessionforge

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

// ErrReviewAwaited refuses the pull request of a session until the default reviewer has read its work.
var ErrReviewAwaited = errors.New("the default reviewer reads the work before its pull request")

// Duo is when the default reviewer of the host reads the work of a session. BeforePullRequest has it read the work
// before the pull request opens, AfterTurn has it read the head at the end of each turn, and Reviewer is the agent
// that reads it, empty when none is set.
type Duo struct {
	BeforePullRequest bool
	AfterTurn         bool
	Reviewer          string
}

func (d *Desk) awaitPreReview(ctx context.Context, sess Session, tree workTree, base string, delegate Delegate) error {
	duo := d.needs.Duo()
	if !d.reviewsBeforeOpen(ctx, sess, duo) {
		return nil
	}
	d.reviewStarts.Lock()
	defer d.reviewStarts.Unlock()
	if sess.AgentReview == nil {
		return d.startPreReview(ctx, sess, tree, base, duo.Reviewer, delegate)
	}
	if sess.AgentReview.Running() {
		return refuse(ErrReviewAwaited, Facts{Session: sess.Name, Value: sess.AgentReview.Session})
	}
	return nil
}

func (d *Desk) reviewsBeforeOpen(ctx context.Context, sess Session, duo Duo) bool {
	if !duo.BeforePullRequest || !reviewerFits(sess, duo) {
		return false
	}
	return authz.PrincipalFrom(ctx).Session == sess.Name
}

func reviewerFits(sess Session, duo Duo) bool {
	return duo.Reviewer != "" && duo.Reviewer != sess.Agent && !sess.Delegated
}

func (d *Desk) startPreReview(ctx context.Context, sess Session, tree workTree, asked, agent string, delegate Delegate) error {
	head, err := tree.head(ctx)
	if err != nil {
		return err
	}
	base, err := tree.baseOr(ctx, asked)
	if err != nil {
		return err
	}
	brief, err := d.needs.Messages.Text(d.needs.Language(sess.Name), clitext.SessionPRPreReviewBrief, clitext.Params{
		clitext.ParamName: termpaint.Escape(sess.Name).String(),
		clitext.ParamBase: termpaint.Escape(base).String(),
		clitext.ParamHead: head,
	})
	if err != nil {
		return err
	}
	review := forge.AgentReview{Agent: agent, Commit: head, State: forge.AgentReviewRunning}
	reviewer, err := d.startReview(ctx, sess.Name, brief, review, delegate)
	if err != nil {
		slog.Warn("default reviewer not started before the pull request", "session", sess.Name, "agent", agent, "err", err)
		return nil
	}
	return refuse(ErrReviewAwaited, Facts{Session: sess.Name, Value: reviewer})
}
