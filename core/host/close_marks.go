package host

import (
	"errors"
	"fmt"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"

	"github.com/Herrscherd/herrscher/core/clitext"
)

var errSessionCloseUnrecorded = clitext.NewMessageError(clitext.HostFaultSessionCloseUnrecorded)

var errSessionCloseInProgress = clitext.NewMessageError(clitext.HostFaultSessionCloseInProgress)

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
	case errors.Is(err, manager.ErrSessionCloseUnsaved):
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

func (h *hub) RefuseResume(name string) error {
	sess, ok := h.st.FindSession(name)
	if !ok {
		return nil
	}
	return h.refuseClosingSession(sess)
}

func (h *hub) Unrecorded(name string) bool {
	sess, ok := h.st.FindSession(name)
	if !ok {
		return false
	}
	mark, marked := h.closes.of(sess)
	return marked && mark.unsaved
}
