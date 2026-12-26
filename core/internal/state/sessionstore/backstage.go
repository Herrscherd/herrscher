package sessionstore

import (
	"github.com/Herrscherd/herrscher/core/internal/session/backstage"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

// Backstage reads the family of each session of Store, with the transcripts kept under Journals.
type Backstage struct {
	Store    *state.State
	Journals string
}

// Find returns the person of the session named name and the sub-agents that ended under it with a transcript.
func (b Backstage) Find(name string) (backstage.Session, bool) {
	recorded, found := b.Store.FindSession(name)
	if !found {
		return backstage.Session{}, false
	}
	session := backstage.Session{Person: b.Store.PersonOfSession(name)}
	for _, agent := range recorded.ClosedAgents {
		if agent.Transcript != "" {
			session.Closed = append(session.Closed, backstage.Closed{Name: agent.Name, Transcript: agent.Transcript, Person: agent.Person})
		}
	}
	return session, true
}

// Children returns the sessions whose parent is name.
func (b Backstage) Children(name string) []string {
	var children []string
	sessions := b.Store.SnapshotSessions()
	for idx := range sessions {
		if sessions[idx].Parent == name {
			children = append(children, sessions[idx].Name)
		}
	}
	return children
}

// Exchanges returns the newest entries of transcript that came from a session, with the number of lines it could not read.
func (b Backstage) Exchanges(transcript string, newest int) ([]transcripts.Entry, int) {
	return transcripts.LastMatching(b.Store.Log(), transcripts.Path(b.Journals, transcript), newest, func(entry transcripts.Entry) bool {
		return entry.From != ""
	})
}
