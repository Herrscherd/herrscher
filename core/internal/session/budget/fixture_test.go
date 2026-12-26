package budget

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

var errDisk = errors.New("the disk is full")

type world struct {
	sessions map[string]Session
	cohort   []string
	spent    map[string]Spent
	refuses  string

	dayCap   float64
	daySpent float64
	dayErr   error

	weighed  []string
	dayReads int
	resumed  []string
}

func newWorld(sessions ...Session) *world {
	w := &world{sessions: make(map[string]Session), spent: make(map[string]Spent)}
	for _, session := range sessions {
		w.sessions[session.Name] = session
		w.cohort = append(w.cohort, session.Name)
	}
	return w
}

func (w *world) budget() *Budget {
	return New(Needs{
		Sessions: w,
		Ledger:   w,
		Resume:   func(session string) { w.resumed = append(w.resumed, session) },
		Log:      slog.New(slog.DiscardHandler),
	})
}

func (w *world) Find(name string) (Session, bool) {
	session, found := w.sessions[name]
	return session, found
}

func (w *world) Cohort(string) []Session {
	members := make([]Session, len(w.cohort))
	for idx, name := range w.cohort {
		members[idx] = w.sessions[name]
	}
	return members
}

func (w *world) Pause(name string, reason pause.Reason) error {
	if w.refuses == name {
		return errDisk
	}
	session := w.sessions[name]
	session.Paused = reason
	w.sessions[name] = session
	return nil
}

func (w *world) Save(session Session) error {
	if w.refuses == session.Name {
		return errDisk
	}
	w.sessions[session.Name] = session
	return nil
}

func (w *world) SpentBy(session string) Spent {
	w.weighed = append(w.weighed, session)
	return w.spent[session]
}

func (w *world) DayCap() float64 {
	return w.dayCap
}

func (w *world) DaySpent() (float64, error) {
	w.dayReads++
	return w.daySpent, w.dayErr
}

func requirePaused(t *testing.T, w *world, name string, want pause.Reason) {
	t.Helper()
	if got := w.sessions[name].Paused; got != want {
		t.Fatalf("pause of %s = %v, want %v", name, got, want)
	}
}
