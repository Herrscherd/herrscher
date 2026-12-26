package localreview

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/reviewview"
)

// View returns what is still open in the review of a session, as the caller sees it. The axes the session read its work along
// are left out once its worktree moved past the commit they were recorded at.
func (d *Desk) View(ctx context.Context, session string) reviewview.Local {
	reviewed, found := d.needs.Sessions.Reviewed(session)
	if !found {
		return reviewview.Local{}
	}
	return reviewview.Local{
		Notes:     agentNotes(reviewed.Notes.Comments),
		Threads:   personThreads(reviewed.Notes.Comments, personOf(authz.PrincipalFrom(ctx))),
		PreReview: d.preReview(ctx, reviewed),
	}
}

func agentNotes(comments []Comment) []reviewview.Note {
	var notes []reviewview.Note
	for idx := range comments {
		comment := &comments[idx]
		if comment.Resolved || !comment.ByAgent {
			continue
		}
		notes = append(notes, reviewview.Note{ID: comment.ID, Path: comment.Path, Line: comment.Line, Agent: comment.Author, Body: comment.Body, CreatedAt: comment.CreatedAt})
	}
	return notes
}

func personThreads(comments []Comment, caller string) []reviewview.Thread {
	var threads []reviewview.Thread
	for idx := range comments {
		comment := &comments[idx]
		if comment.Resolved || comment.ByAgent {
			continue
		}
		threads = append(threads, reviewview.Thread{ID: comment.ID, Path: comment.Path, Line: comment.Line, Comments: conversation(comment, caller)})
	}
	return threads
}

func conversation(comment *Comment, caller string) []reviewview.Comment {
	said := []reviewview.Comment{saidBy(Reply{Author: comment.Author, ByAgent: comment.ByAgent, Body: comment.Body, CreatedAt: comment.CreatedAt}, caller)}
	for _, reply := range comment.Replies {
		said = append(said, saidBy(reply, caller))
	}
	return said
}

func saidBy(message Reply, caller string) reviewview.Comment {
	mine := !message.ByAgent && message.Author == caller
	return reviewview.Comment{Author: message.Author, Body: message.Body, CreatedAt: message.CreatedAt, Reviewer: !message.ByAgent, Mine: &mine}
}

func (d *Desk) preReview(ctx context.Context, session Session) *reviewview.PreReview {
	view := reviewview.PreReview{Axes: axesView(d.axesAtHead(ctx, session)), Check: checkView(session.Check)}
	if len(view.Axes) == 0 && view.Check == nil {
		return nil
	}
	return &view
}

func (d *Desk) axesAtHead(ctx context.Context, session Session) []forge.AxisRemarks {
	if session.PreReview == nil {
		return nil
	}
	head, err := d.needs.Head(ctx, session.Name)
	if err != nil || head != session.PreReview.Commit {
		return nil
	}
	return session.PreReview.Axes
}

func axesView(axes []forge.AxisRemarks) []reviewview.Axis {
	views := make([]reviewview.Axis, 0, len(axes))
	for _, axis := range axes {
		views = append(views, reviewview.Axis{Axis: axis.Axis.String(), Blocking: axis.Remarks})
	}
	return views
}

func checkView(check *Check) *reviewview.Check {
	if check == nil {
		return nil
	}
	return &reviewview.Check{Command: check.Command, State: check.State}
}
