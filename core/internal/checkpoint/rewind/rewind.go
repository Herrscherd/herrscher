// Package rewind takes the checkpoints of a session, turn after turn, and brings a session, or a fork of it, back to one.
package rewind

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
)

// Session is a session as its checkpoints see it: Key files them whatever name the session bears, Dir is where its
// agent runs, and Vendor, Model and Command tell which backend keeps its conversation under ResumeToken.
type Session struct {
	Name        string
	Key         string
	Worktree    string
	Scratch     bool
	Remote      bool
	Dir         string
	Vendor      string
	Model       string
	Command     string
	ResumeToken string
}

// Checkpointable tells whether the session runs in a worktree of its own, on this machine.
func (s Session) Checkpointable() bool {
	return s.Worktree != "" && !s.Scratch && !s.Remote
}

// Daemon is what only the running daemon does to its sessions. Fork creates the session name from what source is made
// of, on the commit base. Discard closes a session, and Resume starts one again on the conversation token.
type Daemon interface {
	Fork(ctx context.Context, source, name, base string) error
	Discard(ctx context.Context, name string) error
	Resume(name, token string) error
}

// Needs is what a Desk works with. Find phrases its own refusal of a session that does not exist. ClaimIdle holds a
// session that has no turn in flight. Conversations opens the conversations of the backend of a session. Daemon answers
// false for a caller that is not served by the running daemon.
type Needs struct {
	Messages      *clitext.Messages
	Store         *checkpoint.Store
	Find          func(name string) (Session, error)
	ClaimIdle     func(name string) (release func(), idle bool)
	Conversations func(session Session) (conversation.Store, error)
	Daemon        func(ctx context.Context) (Daemon, bool)
}

// Desk takes, lists and restores the checkpoints of the sessions.
type Desk struct {
	needs Needs
}

// NewDesk returns the desk that works with needs.
func NewDesk(needs Needs) *Desk {
	return &Desk{needs: needs}
}

// Point is one checkpoint of a session with the files changed since, up to the next one.
type Point struct {
	Index        int
	At           time.Time
	Turn         string
	Text         string
	Conversation string
	Changes      []checkpoint.Change
}

// Points lists the checkpoints of a session, the oldest first.
func (d *Desk) Points(ctx context.Context, name string) ([]Point, error) {
	session, err := d.checkpointed(name)
	if err != nil {
		return nil, err
	}
	entries, err := d.needs.Store.List(ctx, session.Worktree, session.Key)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	current, err := d.needs.Store.Current(ctx, session.Worktree)
	if err != nil {
		return nil, err
	}
	points := make([]Point, 0, len(entries))
	for position, entry := range entries {
		next := current
		if position+1 < len(entries) {
			next = entries[position+1].Commit
		}
		changes, err := d.needs.Store.Changes(ctx, session.Worktree, entry.Commit, next)
		if err != nil {
			return nil, err
		}
		points = append(points, Point{
			Index:        entry.Index,
			At:           entry.At,
			Turn:         entry.Turn,
			Text:         entry.Text,
			Conversation: entry.Conversation,
			Changes:      changes,
		})
	}
	return points, nil
}

// Take files the state of a session as the turn opens on text. The checkpoint keeps the position of the conversation the
// session holds by then, which may have moved since session was read.
func (d *Desk) Take(ctx context.Context, session Session, turn, text string) error {
	if !session.Checkpointable() {
		return &NotCheckpointableError{Name: session.Name}
	}
	current, err := d.needs.Find(session.Name)
	if err != nil {
		current = session
	}
	meta := checkpoint.Meta{Turn: turn, Text: text, Conversation: d.position(current)}
	_, err = d.needs.Store.Take(context.WithoutCancel(ctx), session.Worktree, session.Key, meta)
	return err
}

// Undo brings the files of a session back to what they were before its last rewind.
func (d *Desk) Undo(ctx context.Context, name string) error {
	session, release, err := d.claimed(name)
	if err != nil {
		return err
	}
	defer release()
	return d.needs.Store.Undo(ctx, session.Worktree, session.Key)
}

func (d *Desk) claimed(name string) (Session, func(), error) {
	session, err := d.checkpointed(name)
	if err != nil {
		return Session{}, nil, err
	}
	release, idle := d.needs.ClaimIdle(session.Name)
	if !idle {
		return Session{}, nil, d.needs.Messages.Failure(i18n.English, ErrTurnInFlight, clitext.SessionTurnInFlight, clitext.Params{clitext.ParamName: session.Name})
	}
	return session, release, nil
}

func (d *Desk) checkpointed(name string) (Session, error) {
	session, err := d.needs.Find(name)
	if err != nil {
		return Session{}, err
	}
	if !session.Checkpointable() {
		return Session{}, &NotCheckpointableError{Name: name}
	}
	return session, nil
}
