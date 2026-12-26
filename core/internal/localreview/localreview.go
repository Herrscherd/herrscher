// Package localreview holds the review of a session that no forge holds yet: the comments left on the lines of its worktree,
// what it found when it read its own work, and the last check it ran.
package localreview

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

var (
	// ErrOtherAgent reports an agent that writes on the lines of a session that is not its own.
	ErrOtherAgent = errors.New("an agent only comments its own session")
	// ErrRemote reports a session whose worktree is on another machine.
	ErrRemote = errors.New("the worktree of the session is on another machine")
	// ErrNoWorktree reports a session that has no worktree.
	ErrNoWorktree = errors.New("the session has no worktree")
	// ErrUnreadable reports a worktree whose commit could not be read.
	ErrUnreadable = errors.New("the commit of the session could not be read")
)

// UnknownSessionError reports that no session is named Session.
type UnknownSessionError struct {
	Session string
}

// Error implements error.
func (e *UnknownSessionError) Error() string {
	return fmt.Sprintf("no session named %q", e.Session)
}

// AxesError reports the axes of a review that could not be read from Text.
type AxesError struct {
	Text  string
	Cause error
}

// Error implements error.
func (e *AxesError) Error() string {
	return fmt.Sprintf("review axes %q: %v", e.Text, e.Cause)
}

// Unwrap returns why the axes could not be read.
func (e *AxesError) Unwrap() error { return e.Cause }

// PreReview is the review a session recorded before it opened its pull request: the axes it read along, at one commit.
type PreReview struct {
	Commit string              `json:"commit"`
	Axes   []forge.AxisRemarks `json:"axes"`
}

// Check is the check a session last ran, as the daemon observed it: the command that launched it and its state.
type Check struct {
	Command string
	State   string
}

// Session is what a session knows of its own review. Check is nil when it ran none, and PreReview when it recorded none.
type Session struct {
	Name      string
	Agent     string
	Notes     Notes
	PreReview *PreReview
	Check     *Check
}

// Sessions keeps the review of each session. A change to a session that is not there answers an UnknownSessionError.
type Sessions interface {
	Reviewed(session string) (Session, bool)
	ChangeNotes(session string, change func(Notes) (Notes, error)) error
	RecordPreReview(session string, review PreReview) error
}

// Needs is what a desk works with. Head reads the commit the worktree of a session is at, and refuses with ErrRemote,
// ErrNoWorktree or ErrUnreadable.
type Needs struct {
	Sessions Sessions
	Head     func(ctx context.Context, session string) (string, error)
	Clock    func() time.Time
}

// Desk serves the review of the sessions before a forge holds it.
type Desk struct {
	needs Needs
}

// NewDesk returns a desk that works with needs.
func NewDesk(needs Needs) *Desk {
	return &Desk{needs: needs}
}

// Comments returns the comments a session keeps.
func (d *Desk) Comments(session string) ([]Comment, error) {
	reviewed, err := d.session(session)
	if err != nil {
		return nil, err
	}
	return reviewed.Notes.Comments, nil
}

// Comment keeps what the caller remarks on a line of a session, and returns the identifier of the comment.
func (d *Desk) Comment(ctx context.Context, session string, remark Remark) (string, error) {
	var added Comment
	err := d.write(ctx, session, func(notes Notes, author Author) (Notes, error) {
		changed, comment, err := notes.Add(author, remark, d.needs.Clock())
		added = comment
		return changed, err
	})
	return added.ID, err
}

// Reply adds the answer of the caller to a comment of a session.
func (d *Desk) Reply(ctx context.Context, session, comment, body string) error {
	return d.write(ctx, session, func(notes Notes, author Author) (Notes, error) {
		return notes.Reply(comment, author, body, d.needs.Clock())
	})
}

// Resolve closes a comment of a session on behalf of the caller.
func (d *Desk) Resolve(ctx context.Context, session, comment string) error {
	return d.write(ctx, session, func(notes Notes, author Author) (Notes, error) {
		return notes.Resolve(comment, author)
	})
}

// PreReview records, at the commit its worktree is at, the axes a session read its own work along.
func (d *Desk) PreReview(ctx context.Context, session, axes string) error {
	if _, err := d.session(session); err != nil {
		return err
	}
	parsed, err := forge.ParseAxes(axes)
	if err != nil {
		return &AxesError{Text: axes, Cause: err}
	}
	head, err := d.needs.Head(ctx, session)
	if err != nil {
		return err
	}
	return d.needs.Sessions.RecordPreReview(session, PreReview{Commit: head, Axes: parsed})
}

func (d *Desk) session(name string) (Session, error) {
	reviewed, found := d.needs.Sessions.Reviewed(name)
	if !found {
		return Session{}, &UnknownSessionError{Session: name}
	}
	return reviewed, nil
}

func (d *Desk) write(ctx context.Context, session string, change func(Notes, Author) (Notes, error)) error {
	reviewed, err := d.session(session)
	if err != nil {
		return err
	}
	author, err := authorOn(authz.PrincipalFrom(ctx), reviewed)
	if err != nil {
		return err
	}
	return d.needs.Sessions.ChangeNotes(session, func(notes Notes) (Notes, error) { return change(notes, author) })
}

func authorOn(caller authz.Principal, session Session) (Author, error) {
	if caller.Session == "" {
		return Author{Name: personOf(caller)}, nil
	}
	if caller.Session != session.Name {
		return Author{}, ErrOtherAgent
	}
	return Author{Name: cmp.Or(session.Agent, session.Name), Agent: true}, nil
}

func personOf(caller authz.Principal) string {
	return cmp.Or(caller.ID, authz.LocalPersonID)
}
