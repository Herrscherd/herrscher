package sessionstore

import (
	"log/slog"
	"strconv"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/participants"
	"github.com/Herrscherd/herrscher/core/internal/rtk"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

// Files are the files the sessions of Records leave in Folder. Folds reads the transcripts.
type Files struct {
	Records Records
	Folder  string
	Folds   *transcripts.Cache
	Now     func() time.Time
	Log     *slog.Logger
}

func (f Files) transcript(session string) string {
	return transcripts.Path(f.Folder, session)
}

func (f Files) participants(session string) string {
	return participants.Path(f.Folder, session)
}

func (f Files) warnIfFailed(err error, action, session string) {
	if err != nil {
		f.Log.Warn("best effort step failed", "action", action, "session", session, "err", err)
	}
}

// Traces keeps what the sessions leave in Files.
type Traces struct {
	Files Files
}

// Turns returns the last turns of a session, at most limit of them.
func (t Traces) Turns(session string, limit int) []transcripts.Entry {
	return transcripts.Last(t.Files.Log, t.Files.transcript(session), limit)
}

// Erase removes the files of a session that is closed.
func (t Traces) Erase(session string) {
	files := t.Files
	transcript := files.transcript(session)
	files.warnIfFailed(files.Records.write(func() error { return participants.Remove(files.participants(session)) }), "remove participants", session)
	files.warnIfFailed(files.Records.write(func() error { return transcripts.Remove(transcript) }), "remove transcript", session)
	files.Folds.Forget(transcript)
	files.warnIfFailed(rtk.RemoveCondensed(files.Folder, session), "remove condensed output", session)
}

// Rename moves the files of a session to name, and returns what stayed behind.
func (t Traces) Rename(session, name string) lifecycle.Leftovers {
	files := t.Files
	var left lifecycle.Leftovers
	left.Transcript = files.Records.write(func() error { return state.MoveSessionFile(files.transcript(session), files.transcript(name)) })
	files.Folds.Forget(files.transcript(session))
	left.Participants = files.Records.write(func() error { return state.MoveSessionFile(files.participants(session), files.participants(name)) })
	return left
}

// Register keeps the list of the sessions, and the account of those another one opened.
type Register struct {
	Files Files
}

// Archive records that a session is put aside.
func (r Register) Archive(session string) error {
	return r.Files.Records.write(func() error { return r.Files.Records.Store.SetArchived(session, true) })
}

// Rename records the new name of a session.
func (r Register) Rename(session, name string) error {
	return r.Files.Records.write(func() error { return r.Files.Records.Store.RenameSession(session, name) })
}

// Remove forgets a session. The transcript of a session another one opened is kept with its account, under a name of its own.
func (r Register) Remove(session string) error {
	return r.Files.Records.write(func() error { return r.remove(session) })
}

func (r Register) remove(session string) error {
	store := r.Files.Records.Store
	recorded, found := store.FindSession(session)
	if !found || recorded.Parent == "" || recorded.Parent == session {
		released, err := store.RemoveSession(session)
		if err != nil {
			return err
		}
		r.removeArchives(released)
		return nil
	}
	closed := r.closedAgent(session)
	live, archive := r.Files.transcript(session), r.Files.transcript(closed.Transcript)
	if err := state.MoveSessionFile(live, archive); err != nil {
		return err
	}
	r.Files.Folds.Forget(live)
	released, err := store.RemoveSessionRecordingClosedAgent(session, closed)
	if err != nil {
		r.Files.warnIfFailed(state.MoveSessionFile(archive, live), "restore the transcript of a session whose removal failed", session)
		return err
	}
	r.removeArchives(released)
	return nil
}

func (r Register) removeArchives(released []string) {
	for _, archive := range released {
		r.Files.warnIfFailed(transcripts.Remove(r.Files.transcript(archive)), "remove archived transcript", archive)
	}
}

func (r Register) closedAgent(session string) state.ClosedAgent {
	tally := r.Files.Folds.Tally(r.Files.transcript(session))
	status := tally.Status
	if status == "" {
		status = transcripts.OutcomeOpen
	}
	now := r.Files.Now()
	return state.ClosedAgent{
		Name:       session,
		Status:     status,
		EndedAt:    now.UTC().Format(time.RFC3339),
		Transcript: session + ".closed-" + strconv.FormatInt(now.UnixNano(), 10),
		BusyMs:     tally.BusyMs,
		Cost:       tally.Assistant.Cost,
		Person:     r.Files.Records.Store.PersonOfSession(session),
	}
}
