package presence

import (
	"errors"
	"fmt"
	"sync"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/localized"
)

// The refusals to bring back a session that is being closed, or whose close could not be recorded.
var (
	ErrCloseUnrecorded = localized.NewSentinel(clitext.HostFaultSessionCloseUnrecorded, "the session is stopped because its close was not recorded: its removal could not be saved, so it stays stopped while this daemon runs. Restore the write (disk space, permissions on the state file), then close it again, with force:true if its folder no longer exists. If the daemon restarts first, the session is listed again: if its folder was removed, it shows paused, since that folder is gone")
	ErrCloseInProgress = localized.NewSentinel(clitext.HostFaultSessionCloseInProgress, "the session is being closed and cannot be resumed until its close settles. Wait for the close to finish, then resume it")
)

type closeMark struct {
	incarnation string
	unsaved     bool
}

type closeMarks struct {
	mu    sync.Mutex
	marks map[string]closeMark
}

func (m *closeMarks) begin(name, incarnation string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.marks == nil {
		m.marks = make(map[string]closeMark)
	}
	if mark, ok := m.marks[name]; ok && mark.unsaved && mark.incarnation == incarnation {
		return
	}
	m.marks[name] = closeMark{incarnation: incarnation}
}

func (m *closeMarks) finish(name string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mark, ok := m.marks[name]
	switch {
	case !ok:
	case err == nil:
		delete(m.marks, name)
	case errors.Is(err, lifecycle.ErrCloseUnsaved):
		mark.unsaved = true
		m.marks[name] = mark
	case !mark.unsaved:
		delete(m.marks, name)
	}
}

func (m *closeMarks) rename(oldName, newName string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mark, ok := m.marks[oldName]
	if !ok || !mark.unsaved {
		return
	}
	delete(m.marks, oldName)
	m.marks[newName] = mark
}

func (m *closeMarks) of(sess Session) (closeMark, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mark, ok := m.marks[sess.Name]
	if !ok {
		return closeMark{}, false
	}
	if mark.incarnation != sess.Incarnation {
		delete(m.marks, sess.Name)
		return closeMark{}, false
	}
	return mark, true
}

// BeginClose keeps a session from being brought back while it is closed. The returned function is told how the close ended.
func (k *Keeper) BeginClose(name string) func(error) {
	releasePushes := k.needs.Surroundings.HoldPushes(name)
	k.lifecycle.Lock()
	defer k.lifecycle.Unlock()
	k.closes.begin(name, k.incarnationOf(name))
	reopen := k.needs.Surroundings.SealBacklog(name)
	return func(err error) {
		defer releasePushes()
		k.lifecycle.Lock()
		defer k.lifecycle.Unlock()
		k.closes.finish(name, err)
		if err != nil {
			reopen()
		}
	}
}

func (k *Keeper) refuseClosing(sess Session) error {
	mark, closing := k.closes.of(sess)
	switch {
	case !closing:
		return nil
	case mark.unsaved:
		return fmt.Errorf("%s: %w", sess.Name, ErrCloseUnrecorded)
	default:
		return fmt.Errorf("%s: %w", sess.Name, ErrCloseInProgress)
	}
}

// RefuseResume returns why a session cannot be brought back yet, or nil.
func (k *Keeper) RefuseResume(name string) error {
	sess, recorded := k.needs.Sessions.Find(name)
	if !recorded {
		return nil
	}
	return k.refuseClosing(sess)
}

// Unrecorded reports whether the close of a session was not recorded.
func (k *Keeper) Unrecorded(name string) bool {
	sess, recorded := k.needs.Sessions.Find(name)
	if !recorded {
		return false
	}
	mark, marked := k.closes.of(sess)
	return marked && mark.unsaved
}

// Renamed carries the close of a session that was not recorded over to its new name.
func (k *Keeper) Renamed(oldName, newName string) {
	k.closes.rename(oldName, newName)
}
