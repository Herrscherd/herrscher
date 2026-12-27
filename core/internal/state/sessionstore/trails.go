package sessionstore

import (
	"github.com/Herrscherd/herrscher/core/internal/session/trail"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Trails keeps in the state what the turns of the sessions leave behind.
type Trails struct {
	*state.State
}

// RunOf returns the agent a session runs with, and the marks of its last turns.
func (t Trails) RunOf(session string) (trail.Run, trail.Marks, bool) {
	recorded, found := t.FindSession(session)
	if !found {
		return trail.Run{}, trail.Marks{}, false
	}
	return RunOf(recorded), MarksOf(recorded), true
}

// RunOf returns the agent a recorded session runs with.
func RunOf(recorded state.Session) trail.Run {
	return trail.Run{Session: recorded.Name, Incarnation: recorded.Incarnation, Account: recorded.Account, Vendor: recorded.Vendor, Command: recorded.Cmd}
}

// MarksOf returns the marks a recorded session carries.
func MarksOf(recorded state.Session) trail.Marks {
	return trail.Marks{Interrupted: recorded.InterruptedTurn, Finished: recorded.FinishedTurn}
}
