// Package sessiongit works in the git checkout of a session: it reads where its branch stands, commits, pushes and
// reverts its files, and pushes by itself at the end of the turns when the project asks for it.
package sessiongit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

var (
	// ErrRemote reports a session whose checkout is on another machine.
	ErrRemote = errors.New("the session runs on another host")
	// ErrNoDir reports a session that has no folder.
	ErrNoDir = errors.New("the session has no folder")
	// ErrGone reports a session whose folder is no longer on the disk.
	ErrGone = errors.New("the folder of the session is gone")
	// ErrDetached reports a checkout that is on no branch.
	ErrDetached = errors.New("the checkout is on no branch")
	// ErrRead reports an answer of git that could not be read.
	ErrRead = errors.New("git could not be read")
)

// Session is what git work needs to know of a session. Base is empty when none was recorded, and Dir when the session has no folder.
type Session struct {
	Name   string
	Remote bool
	Dir    string
	Base   string
	Rules  worktreerules.Rules
}

// Sessions finds a session by its name.
type Sessions interface {
	Session(name string) (Session, bool)
}

// UnknownSessionError reports that no session is named Session.
type UnknownSessionError struct {
	Session string
}

// Error implements error.
func (e *UnknownSessionError) Error() string {
	return fmt.Sprintf("no session named %q", e.Session)
}

// Find returns the session named name, or an UnknownSessionError.
func Find(sessions Sessions, name string) (Session, error) {
	session, ok := sessions.Session(name)
	if !ok {
		return Session{}, &UnknownSessionError{Session: name}
	}
	return session, nil
}

// Local refuses a session that has no folder on this machine.
func (s Session) Local() error {
	if s.Remote {
		return ErrRemote
	}
	if s.Dir == "" {
		return ErrNoDir
	}
	return nil
}

// Present refuses a session whose folder is not on the disk of this machine.
func (s Session) Present() error {
	if err := s.Local(); err != nil {
		return err
	}
	if _, err := os.Stat(s.Dir); errors.Is(err, fs.ErrNotExist) {
		return ErrGone
	}
	return nil
}

func (s Session) branch(ctx context.Context) (string, error) {
	branch, err := sessiondiff.Branch(ctx, s.Dir)
	if err != nil {
		return "", err
	}
	if branch == "" {
		return "", ErrDetached
	}
	return branch, nil
}

func (s Session) base(ctx context.Context) (string, error) {
	return s.baseWith(func() (string, error) {
		return sessiondiff.ResolveBase(ctx, s.Dir)
	})
}

func (s Session) baseWith(resolve func() (string, error)) (string, error) {
	base := s.Base
	if base == "" {
		resolved, err := resolve()
		if err != nil {
			return "", err
		}
		base = resolved
	}
	if err := gitref.CheckBase(base); err != nil {
		return "", err
	}
	return base, nil
}

func failure(sentinel, err error) error {
	return fmt.Errorf("%w: %w", sentinel, err)
}

func onOrigin(branch string) string {
	return checkout.OriginRemote + "/" + branch
}
