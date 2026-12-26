package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type sessionNote struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Line      int       `json:"line"`
	Agent     string    `json:"agent"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

type preReviewAxisView struct {
	Axis     string `json:"axis"`
	Blocking int    `json:"blocking"`
}

type preReviewCheckView struct {
	Command string `json:"command"`
	State   string `json:"state"`
}

type preReviewView struct {
	Axes  []preReviewAxisView `json:"axes,omitempty"`
	Check *preReviewCheckView `json:"check,omitempty"`
}

type sessionReviewExtras struct {
	Notes     []sessionNote         `json:"notes,omitempty"`
	Threads   []forgecmd.ThreadView `json:"threads,omitempty"`
	PreReview *preReviewView        `json:"preReview,omitempty"`
}

func sessionReviewExtrasOf(ctx context.Context, dir string, sess state.Session, store *state.State) sessionReviewExtras {
	return sessionReviewExtras{
		Notes:     openAgentNotes(sess.LineComments),
		Threads:   openPersonThreads(sess.LineComments, personIDOf(authz.PrincipalFrom(ctx))),
		PreReview: preReviewOf(ctx, dir, sess.PreReview, checkViewOf(store.CheckRunOf(sess.Name))),
	}
}

func openAgentNotes(comments []state.LineComment) []sessionNote {
	var notes []sessionNote
	for i := range comments {
		comment := &comments[i]
		if comment.Resolved || !comment.ByAgent {
			continue
		}
		notes = append(notes, sessionNote{ID: comment.ID, Path: comment.Path, Line: comment.Line, Agent: comment.Author, Body: comment.Body, CreatedAt: comment.CreatedAt})
	}
	return notes
}

func openPersonThreads(comments []state.LineComment, caller string) []forgecmd.ThreadView {
	var threads []forgecmd.ThreadView
	for i := range comments {
		comment := &comments[i]
		if comment.Resolved || comment.ByAgent {
			continue
		}
		threads = append(threads, forgecmd.ThreadView{ID: comment.ID, Path: comment.Path, Line: comment.Line, Comments: threadComments(comment, caller)})
	}
	return threads
}

func threadComments(comment *state.LineComment, caller string) []forgecmd.CommentView {
	views := []forgecmd.CommentView{commentViewOf(comment.Author, comment.ByAgent, comment.Body, comment.CreatedAt, caller)}
	for _, reply := range comment.Replies {
		views = append(views, commentViewOf(reply.Author, reply.ByAgent, reply.Body, reply.CreatedAt, caller))
	}
	return views
}

func commentViewOf(author string, byAgent bool, body string, at time.Time, caller string) forgecmd.CommentView {
	mine := !byAgent && author == caller
	return forgecmd.CommentView{Author: author, Body: body, CreatedAt: at, Reviewer: !byAgent, Mine: &mine}
}

func checkViewOf(run state.CheckRun, ok bool) *preReviewCheckView {
	if !ok {
		return nil
	}
	return &preReviewCheckView{Command: run.Command, State: run.State}
}

func preReviewOf(ctx context.Context, dir string, review *state.PreReview, check *preReviewCheckView) *preReviewView {
	view := preReviewView{Axes: reviewAxesOf(ctx, dir, review), Check: check}
	if len(view.Axes) == 0 && view.Check == nil {
		return nil
	}
	return &view
}

func reviewAxesOf(ctx context.Context, dir string, review *state.PreReview) []preReviewAxisView {
	if review == nil {
		return nil
	}
	head, err := sessiondiff.Head(ctx, dir)
	if err != nil || head != review.Commit {
		return nil
	}
	axes := make([]preReviewAxisView, 0, len(review.Axes))
	for _, axis := range review.Axes {
		axes = append(axes, preReviewAxisView{Axis: axis.Axis.String(), Blocking: axis.Remarks})
	}
	return axes
}
