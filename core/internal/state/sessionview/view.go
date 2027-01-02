// Package sessionview reads the recorded sessions as their readers show them: the state, joined with their transcripts, their
// branches and what they are doing now.
package sessionview

import (
	"cmp"
	"log/slog"
	"os"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/session/participants"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// Turns tells what a live session is doing now.
type Turns interface {
	TurnStartedAt(name string) (time.Time, bool)
	ActivityOf(name string) (string, bool)
}

// Waits tells which MCP server a held turn of a live session waits for, if any.
type Waits interface {
	WaitingFor(name string) (string, bool)
}

// Needs is what a View reads.
type Needs struct {
	Store        *state.State
	Tallies      *transcripts.Cache
	Journals     string
	Branches     worktree.BranchReader
	Turns        Turns
	Waits        Waits
	Coordination func(name string) (coordination.View, bool)
	Channel      func(session state.Session) string
	Log          *slog.Logger
}

// View reads the recorded sessions.
type View struct {
	needs Needs
}

// New returns a View over needs.
func New(needs Needs) *View {
	return &View{needs: needs}
}

// Entries returns every session as a listing for a person shows it.
func (v *View) Entries() []roster.Entry {
	sessions := v.needs.Store.SnapshotSessions()
	entries := make([]roster.Entry, 0, len(sessions))
	for idx := range sessions {
		session := sessions[idx]
		record := session.PullRequestRecord()
		entries = append(entries, roster.Entry{
			Name:        session.Name,
			Type:        session.Type,
			Channel:     v.needs.Channel(session),
			PullRequest: roster.PullRequest{Number: record.Number, State: record.State, Draft: record.Draft},
		})
	}
	return entries
}

// Participants returns who wrote in the session called name.
func (v *View) Participants(name string) []string {
	return participants.Read(v.needs.Log, participants.Path(v.needs.Journals, name))
}

// Mode returns the approval mode of the session called name.
func (v *View) Mode(name string) (string, bool) {
	session, found := v.needs.Store.FindSession(name)
	if !found {
		return "", false
	}
	return cmp.Or(session.Approvals, approval.ModeAsk.String()), true
}

// Conversation returns every entry of the conversation of name, and whether a session or a transcript exists under that name.
func (v *View) Conversation(name string) ([]transcripts.Entry, bool) {
	path := transcripts.Path(v.needs.Journals, name)
	if _, err := os.Stat(path); err == nil {
		return transcripts.Read(v.needs.Log, path, 0), true
	}
	_, recorded := v.needs.Store.FindSession(name)
	return nil, recorded
}

// LastEntries returns the last entries of the conversation of name, at most limit of them.
func (v *View) LastEntries(name string, limit int) []transcripts.Entry {
	return transcripts.Last(v.needs.Log, transcripts.Path(v.needs.Journals, name), limit)
}
