// Package openshells follows the shell commands an agent runs: the last one still open when a session
// stops, and the check it runs on its own work.
package openshells

import (
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/turnsummary"
	"github.com/Herrscherd/herrscher/core/timeline"
)

type command struct {
	call string
	line string
}

// Shells holds the commands of every session. Its zero value is ready, and safe for concurrent use.
type Shells struct {
	mu     sync.Mutex
	open   map[string][]command
	checks map[string]*turnsummary.CheckRuns
}

// Follows reports whether an event changes what the shells hold.
func Follows(event contracts.Event) bool {
	_, isCall := timeline.ToolCallOf(event.Body)
	return isCall || endsTurn(event)
}

// Observe takes in one event of a session.
func (s *Shells) Observe(session string, event contracts.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if endsTurn(event) {
		delete(s.open, session)
		if runs, checked := s.checks[session]; checked {
			runs.EndTurn()
		}
		return
	}
	call, isCall := timeline.ToolCallOf(event.Body)
	if !isCall {
		return
	}
	s.checksOf(session).Observe(call)
	if call.State == contracts.ToolCallStarted {
		if call.Command != "" {
			s.start(session, command{call: call.ID, line: call.Command})
		}
		return
	}
	if running, found := s.open[session]; found {
		s.open[session] = slices.DeleteFunc(running, func(started command) bool { return started.call == call.ID })
	}
}

// Check returns the last check of a session, and false when it ran none.
func (s *Shells) Check(session string) (turnsummary.Check, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	runs, checked := s.checks[session]
	if !checked {
		return turnsummary.Check{}, false
	}
	return runs.Current()
}

// Forget drops everything about a session.
func (s *Shells) Forget(session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drop(session)
}

// Rename keeps what a session holds under its new name.
func (s *Shells) Rename(former, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if running, found := s.open[former]; found {
		delete(s.open, former)
		s.open[name] = running
	}
	if runs, checked := s.checks[former]; checked {
		delete(s.checks, former)
		s.checks[name] = runs
	}
}

// Take forgets a session and returns the last command it left open, empty when it left none.
func (s *Shells) Take(session string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	running := s.open[session]
	s.drop(session)
	if len(running) == 0 {
		return ""
	}
	return running[len(running)-1].line
}

func (s *Shells) drop(session string) {
	delete(s.open, session)
	delete(s.checks, session)
}

func (s *Shells) start(session string, started command) {
	if s.open == nil {
		s.open = make(map[string][]command)
	}
	s.open[session] = append(s.open[session], started)
}

func (s *Shells) checksOf(session string) *turnsummary.CheckRuns {
	if s.checks == nil {
		s.checks = make(map[string]*turnsummary.CheckRuns)
	}
	runs, checked := s.checks[session]
	if !checked {
		runs = &turnsummary.CheckRuns{}
		s.checks[session] = runs
	}
	return runs
}

func endsTurn(event contracts.Event) bool {
	_, isReply := event.Body.(contracts.ReplyEvent)
	return isReply
}
