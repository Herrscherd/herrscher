// Package board says where each session stands: waiting for an answer, at work, finished and unread, or idle.
package board

import "time"

// State is where a session stands.
type State string

// The states of a session, from the one that calls most for a person to the one that calls least.
const (
	Waiting  State = "waiting"
	Working  State = "working"
	Archived State = "archived"
	Unknown  State = "unknown"
	Review   State = "review"
	Idle     State = "idle"
)

// Facts is what the state of a session is read from. Complete tells that its transcript was read to its end.
type Facts struct {
	Waiting  bool
	Working  bool
	Archived bool
	Complete bool
	LastDone string
	SeenAt   time.Time
}

// StateOf returns the state that facts describe.
func StateOf(facts Facts) State {
	switch {
	case facts.Waiting:
		return Waiting
	case facts.Working:
		return Working
	case facts.Archived:
		return Archived
	case !facts.Complete:
		return Unknown
	case facts.unread():
		return Review
	default:
		return Idle
	}
}

func (f Facts) unread() bool {
	done, err := time.Parse(time.RFC3339, f.LastDone)
	return err == nil && done.After(f.SeenAt)
}
