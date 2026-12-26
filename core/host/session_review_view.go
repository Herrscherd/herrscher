package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/reviewview"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func localReviewOf(store *state.State) func(context.Context, sessiongit.Session) reviewview.Local {
	return func(ctx context.Context, checkout sessiongit.Session) reviewview.Local {
		sess, ok := store.FindSession(checkout.Name)
		if !ok {
			return reviewview.Local{}
		}
		return reviewview.Local{
			Notes:     openAgentNotes(sess.LineComments),
			Threads:   openPersonThreads(sess.LineComments, personIDOf(authz.PrincipalFrom(ctx))),
			PreReview: preReviewOf(ctx, checkout.Dir, sess.PreReview, checkViewOf(store.CheckRunOf(sess.Name))),
		}
	}
}

func openAgentNotes(comments []state.LineComment) []reviewview.Note {
	var notes []reviewview.Note
	for i := range comments {
		comment := &comments[i]
		if comment.Resolved || !comment.ByAgent {
			continue
		}
		notes = append(notes, reviewview.Note{ID: comment.ID, Path: comment.Path, Line: comment.Line, Agent: comment.Author, Body: comment.Body, CreatedAt: comment.CreatedAt})
	}
	return notes
}

func openPersonThreads(comments []state.LineComment, caller string) []reviewview.Thread {
	var threads []reviewview.Thread
	for i := range comments {
		comment := &comments[i]
		if comment.Resolved || comment.ByAgent {
			continue
		}
		threads = append(threads, reviewview.Thread{ID: comment.ID, Path: comment.Path, Line: comment.Line, Comments: threadComments(comment, caller)})
	}
	return threads
}

func threadComments(comment *state.LineComment, caller string) []reviewview.Comment {
	views := []reviewview.Comment{commentViewOf(comment.Author, comment.ByAgent, comment.Body, comment.CreatedAt, caller)}
	for _, reply := range comment.Replies {
		views = append(views, commentViewOf(reply.Author, reply.ByAgent, reply.Body, reply.CreatedAt, caller))
	}
	return views
}

func commentViewOf(author string, byAgent bool, body string, createdAt time.Time, caller string) reviewview.Comment {
	mine := !byAgent && author == caller
	return reviewview.Comment{Author: author, Body: body, CreatedAt: createdAt, Reviewer: !byAgent, Mine: &mine}
}

func checkViewOf(run state.CheckRun, ok bool) *reviewview.Check {
	if !ok {
		return nil
	}
	return &reviewview.Check{Command: run.Command, State: run.State}
}

func preReviewOf(ctx context.Context, dir string, review *state.PreReview, check *reviewview.Check) *reviewview.PreReview {
	view := reviewview.PreReview{Axes: reviewAxesOf(ctx, dir, review), Check: check}
	if len(view.Axes) == 0 && view.Check == nil {
		return nil
	}
	return &view
}

func reviewAxesOf(ctx context.Context, dir string, review *state.PreReview) []reviewview.Axis {
	if review == nil {
		return nil
	}
	head, err := sessiondiff.Head(ctx, dir)
	if err != nil || head != review.Commit {
		return nil
	}
	axes := make([]reviewview.Axis, 0, len(review.Axes))
	for _, axis := range review.Axes {
		axes = append(axes, reviewview.Axis{Axis: axis.Axis.String(), Blocking: axis.Remarks})
	}
	return axes
}
