package voice

import (
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Signature marks the events of a session with the run of the session, the agent and the turn that they
// belong to. It is safe for concurrent use.
type Signature struct {
	incarnation string
	agent       string

	mu     sync.RWMutex
	active string
	pick   string
}

// NewSignature returns the signature of one run of a session, outside of any turn.
func NewSignature(incarnation, agent string) *Signature {
	return &Signature{incarnation: incarnation, agent: agent}
}

// RenameAgent makes what follows carry the name to instead of from when the signature names from.
func (s *Signature) RenameAgent(from, to string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.agent == from {
		s.agent = to
	}
}

// Open signs what follows as the turn of the agent named turnID.
func (s *Signature) Open(turnID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active = turnID
}

// Pick signs what follows as the answer to a choice, which no agent signs.
func (s *Signature) Pick(turnID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active, s.pick = "", turnID
}

// Clear signs what follows as outside of any turn.
func (s *Signature) Clear() {
	s.Pick("")
}

// TurnID names the turn or the choice being answered. It is empty outside of both.
func (s *Signature) TurnID() string {
	turnID, _, _ := s.current()
	return turnID
}

// Sign returns event with the marks of the session in place of its own.
func (s *Signature) Sign(event contracts.Event) contracts.Event {
	turnID, byAgent, agent := s.current()
	event.TurnID = turnID
	event.Agent = ""
	if byAgent {
		event.Agent = agent
	}
	return s.Own(event)
}

// Own returns event marked with the run of the session only: it keeps the turn that it names.
func (s *Signature) Own(event contracts.Event) contracts.Event {
	event.SessionIncarnation = s.incarnation
	return event
}

// Stamp signs event for the readers of the session, who do not get the context of its turn.
func (s *Signature) Stamp(event contracts.Event) contracts.Event {
	if input, isInput := event.Body.(contracts.InputEvent); isInput {
		input.Turn = nil
		event.Body = input
	}
	return s.Sign(event)
}

func (s *Signature) current() (string, bool, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.active != "" {
		return s.active, true, s.agent
	}
	return s.pick, false, s.agent
}
