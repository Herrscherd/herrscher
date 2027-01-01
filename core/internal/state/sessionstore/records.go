// Package sessionstore gives the recorded sessions to their life cycle, and records what it changes.
package sessionstore

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

// Writes is told when a write starts and when it ends, so that a stopping daemon waits for the writes in flight.
type Writes interface {
	Begin() func()
}

// Records reads and changes the sessions of Store.
type Records struct {
	Store  *state.State
	Writes Writes
}

func (r Records) write(change func() error) error {
	end := r.Writes.Begin()
	defer end()
	return change()
}

// Find returns the session named name.
func (r Records) Find(name string) (lifecycle.Session, bool) {
	recorded, found := r.Store.FindSession(name)
	if !found {
		return lifecycle.Session{}, false
	}
	return SessionOf(recorded), true
}

// Count returns how many sessions are recorded.
func (r Records) Count() int {
	return len(r.Store.SnapshotSessions())
}

// Ancestry returns name and the sessions it descends from.
func (r Records) Ancestry(name string) []string {
	return state.TreeChain(r.Store.SnapshotSessions(), name)
}

// Home returns the conversation the sessions of the instance open under.
func (r Records) Home() home.Ref {
	return r.Store.Home
}

// Title returns the name of a session as its conversation shows it.
func (r Records) Title(name string) string {
	return r.Store.QualifiedName(name)
}

// Defaults returns the settings of the instance a new session takes.
func (r Records) Defaults() lifecycle.Defaults {
	defaults := r.Store.ExecutionDefaults()
	return lifecycle.Defaults{Approvals: defaults.Mode, SessionCost: defaults.SessionCost}
}

// Parked returns how many turns wait for the session named name.
func (r Records) Parked(name string) int {
	return len(r.Store.ParkedTurns(name))
}

// Schedules returns every recorded schedule.
func (r Records) Schedules() []schedule.Schedule {
	return r.Store.SnapshotSchedules()
}

// FolderGone reports whether the folder the session named name runs in no longer exists.
func (r Records) FolderGone(name string) bool {
	recorded, found := r.Store.FindSession(name)
	if !found {
		return false
	}
	_, gone := supervisor.MissingDir(Supervised(recorded))
	return gone
}

// RetiresAfterMerge tells whether closing name deletes its branches once they are merged: its project asks for it, and
// the session worked on this machine in a worktree of its own.
func (r Records) RetiresAfterMerge(name string) bool {
	if r.Store.SessionWorktreeRules(name).AfterMergeRule() != worktreerules.AfterMergeDelete {
		return false
	}
	session, found := r.Store.FindSession(name)
	return found && session.Host == "" && session.Worktree != "" && !session.Scratch
}

// Hold records reason as why a session is paused, unless it is paused already.
func (r Records) Hold(session string, reason pause.Reason) error {
	return r.write(func() error { return r.Store.HoldPausedReason(session, reason) })
}

// Lift forgets reason when it is why a session is paused.
func (r Records) Lift(session string, reason pause.Reason) error {
	return r.write(func() error { return r.Store.LiftPausedReason(session, reason) })
}

// SetRuntime records what a session runs from its next start, and forgets the conversation its backend kept.
func (r Records) SetRuntime(session string, runtime launch.Runtime) error {
	return r.changeListed(session, func() (bool, error) {
		return r.Store.SetBackendTarget(session, runtime.Vendor, runtime.Cmd, runtime.Model)
	})
}

// SetCommand records the command line a session starts.
func (r Records) SetCommand(session, cmd string) error {
	return r.changeListed(session, func() (bool, error) { return r.Store.SetSessionCmd(session, cmd) })
}

func (r Records) changeListed(session string, change func() (bool, error)) error {
	listed := false
	err := r.write(func() error {
		changed, changeErr := change()
		listed = changed
		return changeErr
	})
	if !listed {
		return &roster.NotFoundError{Name: session}
	}
	return err
}

// RestoreRuntime records what prior ran, and the conversation its backend kept.
func (r Records) RestoreRuntime(prior lifecycle.Session) error {
	return r.write(func() error {
		_, err := r.Store.SetBackendTarget(prior.Name, prior.Runtime.Vendor, prior.Runtime.Cmd, prior.Runtime.Model)
		return errors.Join(err, r.Store.SetResumeToken(prior.Name, prior.ResumeToken))
	})
}

// SetSoulFingerprint records the persona a session was last launched with.
func (r Records) SetSoulFingerprint(session, fingerprint string) error {
	return r.changeListed(session, func() (bool, error) { return r.Store.SetSoulFingerprint(session, fingerprint) })
}

// SetApprovals records the approval mode of a session.
func (r Records) SetApprovals(session, mode string) error {
	return r.write(func() error { return r.Store.SetSessionApprovals(session, mode) })
}
