// Package trail records what the turns of a session leave behind: the mark of the running turn, the token
// that resumes the conversation, the lines of the transcript and the people who took part. A daemon that
// stops in the middle of a turn finds the mark at its next start and says that the turn was cut.
package trail

import (
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/participants"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const interruptionLookback = 200

// Run is the agent a session ran a turn with. A token given by one run does not resume another.
type Run struct {
	Session     string
	Incarnation string
	Account     string
	Vendor      string
	Command     string
}

// Marks names the last turn that opened and was not settled, and the last one that ended.
type Marks struct {
	Interrupted string
	Finished    string
}

// Store keeps the marks and the token of the sessions.
type Store interface {
	RunOf(session string) (Run, Marks, bool)
	SetTaskDone(session string, done bool) error
	SetInterruptedTurn(session, turnID string) error
	SetFinishedTurnAndResumeToken(session, turnID, token string) error
	ClearTurnMark(session, turnID string) error
	SetResumeToken(session, token string) error
	SetProjectPinned(session, project string) error
	FailAgentReviewBy(session, incarnation string) (bool, error)
}

// Needs is what a trail asks of its host. Folder holds the transcripts and the lists of participants. Warn
// tells the operator that something about a session could not be written.
type Needs struct {
	Store  Store
	Folder string
	Writes *inflight.Writes
	Warn   func(session string, cause error, key clitext.Key, params clitext.Params)
	Now    func() time.Time
	Log    *slog.Logger
}

// Trail records what the turns of the sessions leave behind.
type Trail struct {
	needs Needs
}

// New returns a trail that writes in the folder and the store of needs.
func New(needs Needs) *Trail {
	return &Trail{needs: needs}
}

// Under returns the same trail with its writes counted in another group, which a caller may wait for alone.
func (t *Trail) Under(writes *inflight.Writes) *Trail {
	needs := t.needs
	needs.Writes = writes
	return New(needs)
}

// Open marks a turn as running. The turn cut before it is announced first: as long as that line cannot be
// written, its mark stays and the new turn has none.
func (t *Trail) Open(session, turnID string) {
	if _, marks, found := t.needs.Store.RunOf(session); found && !t.Announce(session, marks) {
		return
	}
	end := t.needs.Writes.Begin()
	defer end()
	t.reopenTask(session)
	if err := t.needs.Store.SetInterruptedTurn(session, turnID); err != nil {
		t.needs.Warn(session, err, clitext.WarnSessionTurnMarkSet, clitext.Params{clitext.ParamName: session})
	}
}

// ReopenTask takes back the word of a session that said its task was done.
func (t *Trail) ReopenTask(session string) {
	end := t.needs.Writes.Begin()
	defer end()
	t.reopenTask(session)
}

func (t *Trail) reopenTask(session string) {
	if err := t.needs.Store.SetTaskDone(session, false); err != nil {
		t.needs.Log.Warn("task done mark not cleared", "session", session, "err", err)
	}
}

// Finish records that a turn ended, with the token that resumes the conversation if the session still runs
// the same agent. A review the turn was to give and did not is failed.
func (t *Trail) Finish(run Run, turnID, token string) {
	if !t.stillRuns(run) {
		token = ""
	}
	t.finish(run.Session, turnID, token)
	t.failReview(run)
}

func (t *Trail) finish(session, turnID, token string) {
	end := t.needs.Writes.Begin()
	defer end()
	if err := t.needs.Store.SetFinishedTurnAndResumeToken(session, turnID, token); err != nil {
		t.needs.Warn(session, err, clitext.WarnSessionTurnMarkSet, clitext.Params{clitext.ParamName: session})
	}
}

// Interrupt records that a person cut a turn, with the token that resumes the conversation if there is one.
func (t *Trail) Interrupt(run Run, token string) {
	if token != "" && t.stillRuns(run) {
		t.KeepToken(run.Session, token)
	}
	t.failReview(run)
}

// Settle clears the mark of a turn whose lines are all written.
func (t *Trail) Settle(session, turnID string) {
	end := t.needs.Writes.Begin()
	defer end()
	if err := t.needs.Store.ClearTurnMark(session, turnID); err != nil {
		t.needs.Warn(session, err, clitext.WarnSessionTurnMarkClear, clitext.Params{clitext.ParamName: session})
	}
}

// KeepToken records the token that resumes the conversation of a session.
func (t *Trail) KeepToken(session, token string) {
	end := t.needs.Writes.Begin()
	defer end()
	if err := t.needs.Store.SetResumeToken(session, token); err != nil {
		t.needs.Warn(session, err, clitext.WarnSessionResumeToken, clitext.Params{clitext.ParamName: session})
	}
}

// Announce writes in the transcript that the marked turn was cut, once, and clears its mark. It returns
// false when the line could not be written: the mark then stays for the next try.
func (t *Trail) Announce(session string, marks Marks) bool {
	if marks.Interrupted == "" {
		return true
	}
	if marks.Finished != marks.Interrupted && !t.announced(session, marks.Interrupted) {
		if err := t.Record(session, EntryOf(record.Interruption(marks.Interrupted, t.needs.Now().UTC()))); err != nil {
			return false
		}
	}
	t.Settle(session, marks.Interrupted)
	return true
}

func (t *Trail) announced(session, turnID string) bool {
	entries := transcripts.Last(t.needs.Log, t.transcript(session), interruptionLookback)
	for i := range entries {
		if entries[i].Kind == transcripts.KindTurnInterrupted && entries[i].TurnID == turnID {
			return true
		}
	}
	return false
}

// Record writes an entry in the transcript of a session, and warns when it cannot.
func (t *Trail) Record(session string, entry transcripts.Entry) error {
	err := t.Write(session, entry)
	if err != nil {
		t.needs.Warn(session, err, clitext.WarnSessionTranscript, clitext.Params{clitext.ParamName: session})
	}
	return err
}

// Write writes an entry in the transcript of a session.
func (t *Trail) Write(session string, entry transcripts.Entry) error {
	end := t.needs.Writes.Begin()
	defer end()
	return transcripts.Append(t.needs.Log, t.transcript(session), entry)
}

func (t *Trail) transcript(session string) string {
	return transcripts.Path(t.needs.Folder, session)
}

// Joined records that a person took part in the conversation of a session.
func (t *Trail) Joined(session, personID string) {
	end := t.needs.Writes.Begin()
	defer end()
	_, err := participants.Append(t.needs.Log, participants.Path(t.needs.Folder, session), personID)
	obs.LogCleanup(err)
}

// Pin records the memory project the conversation of a session settled on.
func (t *Trail) Pin(session, project string) {
	end := t.needs.Writes.Begin()
	defer end()
	if err := t.needs.Store.SetProjectPinned(session, project); err != nil {
		t.needs.Warn(session, err, clitext.WarnSessionProjectPin, clitext.Params{clitext.ParamName: session})
	}
}

func (t *Trail) stillRuns(run Run) bool {
	current, _, found := t.needs.Store.RunOf(run.Session)
	return found && current.Account == run.Account && current.Vendor == run.Vendor && current.Command == run.Command
}

func (t *Trail) failReview(run Run) {
	end := t.needs.Writes.Begin()
	defer end()
	if _, err := t.needs.Store.FailAgentReviewBy(run.Session, run.Incarnation); err != nil {
		t.needs.Warn(run.Session, err, clitext.WarnSessionReviewFailed, clitext.Params{clitext.ParamName: run.Session})
	}
}
