package host

import (
	"errors"
	"fmt"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errSessionCloseUnrecorded = errors.New("the session is stopped because its close was not recorded: its removal could not be saved, so it stays stopped while this daemon runs. Restore the write (disk space, permissions on the state file), then close it again, with force:true if its folder no longer exists. If the daemon restarts first, it starts the session again, and its bridge cannot start while the folder is missing: the daemon log shows it")

var errSessionCloseInProgress = errors.New("the session is being closed and cannot be resumed until its close settles. Wait for the close to finish, then resume it")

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
	m.marks[name] = closeMark{incarnation: incarnation}
}

func (m *closeMarks) finish(name string, unsaved bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mark, ok := m.marks[name]
	if !ok {
		return
	}
	if !unsaved {
		delete(m.marks, name)
		return
	}
	mark.unsaved = true
	m.marks[name] = mark
}

func (m *closeMarks) of(sess state.Session) (closeMark, bool) {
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

func (m *closeMarks) forget(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.marks, name)
}

func (h *hub) refuseClosingSession(sess state.Session) error {
	mark, ok := h.closes.of(sess)
	switch {
	case !ok:
		return nil
	case mark.unsaved:
		return h.localized(fmt.Errorf("%s: %w", sess.Name, errSessionCloseUnrecorded))
	default:
		return h.localized(fmt.Errorf("%s: %w", sess.Name, errSessionCloseInProgress))
	}
}
