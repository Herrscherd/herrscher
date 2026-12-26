package rewind

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
)

// Scope is the part of a session a rewind brings back.
type Scope string

const (
	// Code brings back the files of the worktree.
	Code Scope = "code"
	// Conversation brings back what was said.
	Conversation Scope = "conversation"
	// Both brings back the files and what was said.
	Both Scope = "both"
)

// Scopes lists every scope.
func Scopes() []Scope {
	return []Scope{Code, Conversation, Both}
}

// ParseScope returns the scope that text names, or ErrScopeUnknown.
func ParseScope(text string) (Scope, error) {
	scope := Scope(text)
	if !slices.Contains(Scopes(), scope) {
		return "", ErrScopeUnknown
	}
	return scope, nil
}

// Rewind brings the scope of a session back to its checkpoint at position. Nothing is touched when the conversation is
// asked for and cannot be brought back.
func (d *Desk) Rewind(ctx context.Context, name string, position int, scope Scope) error {
	session, release, err := d.claimed(name)
	if err != nil {
		return err
	}
	defer release()
	entry, err := d.needs.Store.Get(ctx, session.Worktree, session.Key, position)
	if err != nil {
		return err
	}
	if scope == Code {
		return d.restoreFiles(ctx, session, position)
	}
	resume, err := d.conversationAt(ctx, session, entry)
	if err != nil {
		return err
	}
	if scope == Both {
		if err := d.restoreFiles(ctx, session, position); err != nil {
			return err
		}
	}
	return resume()
}

func (d *Desk) restoreFiles(ctx context.Context, session Session, position int) error {
	_, err := d.needs.Store.Restore(ctx, session.Worktree, session.Key, position)
	return err
}

func (d *Desk) conversationAt(ctx context.Context, session Session, entry checkpoint.Entry) (func() error, error) {
	if !holdsConversation(entry) {
		return nil, ErrConversationRestore
	}
	daemon, running := d.needs.Daemon(ctx)
	if !running {
		return nil, ErrRewindNeedsDaemon
	}
	token, err := d.carry(session, entry, session.Dir)
	if err != nil {
		return nil, err
	}
	return func() error {
		if err := daemon.Resume(session.Name, token); err != nil {
			return d.needs.Messages.CausedFailure(i18n.English, err, clitext.CheckpointRewindResume, clitext.Params{clitext.ParamName: session.Name})
		}
		return nil
	}, nil
}
