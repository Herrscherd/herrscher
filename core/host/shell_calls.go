package host

import (
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/turnsummary"
)

type openShell struct {
	id      string
	command string
}

type openShells struct {
	mu       sync.Mutex
	sessions map[string][]openShell
	checks   map[string]*turnsummary.CheckRuns
}

func (o *openShells) observe(session string, event contracts.Event) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if endsTurn(event) {
		delete(o.sessions, session)
		if runs, ok := o.checks[session]; ok {
			runs.EndTurn()
		}
		return
	}
	if event.ToolCall == nil {
		return
	}
	o.checkRuns(session).Observe(*event.ToolCall)
	if event.ToolCall.State == contracts.ToolCallStarted {
		if event.ToolCall.Command != "" {
			o.start(session, openShell{id: event.ToolCall.ID, command: event.ToolCall.Command})
		}
		return
	}
	running, open := o.sessions[session]
	if !open {
		return
	}
	o.sessions[session] = slices.DeleteFunc(running, func(shell openShell) bool { return shell.id == event.ToolCall.ID })
}

func (o *openShells) start(session string, shell openShell) {
	if o.sessions == nil {
		o.sessions = make(map[string][]openShell)
	}
	o.sessions[session] = append(o.sessions[session], shell)
}

func (o *openShells) checkRuns(session string) *turnsummary.CheckRuns {
	if o.checks == nil {
		o.checks = make(map[string]*turnsummary.CheckRuns)
	}
	runs, ok := o.checks[session]
	if !ok {
		runs = &turnsummary.CheckRuns{}
		o.checks[session] = runs
	}
	return runs
}

func (o *openShells) check(session string) (turnsummary.Check, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	runs, ok := o.checks[session]
	if !ok {
		return turnsummary.Check{}, false
	}
	return runs.Current()
}

func (o *openShells) forget(session string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.sessions, session)
	delete(o.checks, session)
}

func (o *openShells) rename(oldName, newName string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if running, ok := o.sessions[oldName]; ok {
		delete(o.sessions, oldName)
		o.sessions[newName] = running
	}
	if runs, ok := o.checks[oldName]; ok {
		delete(o.checks, oldName)
		o.checks[newName] = runs
	}
}

func (o *openShells) take(session string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	running := o.sessions[session]
	delete(o.sessions, session)
	delete(o.checks, session)
	if len(running) == 0 {
		return ""
	}
	return running[len(running)-1].command
}

func endsTurn(event contracts.Event) bool {
	return event.T == eventwire.EventReply && event.Done
}

func movesCheck(event contracts.Event) bool {
	return event.ToolCall != nil || endsTurn(event)
}

func (h *hub) shellTap(session, incarnation string) func(contracts.Event) {
	publish := eventTap(h.eventPublisher, session)
	if publish == nil {
		return nil
	}
	return func(event contracts.Event) {
		if name, present := h.currentName(incarnation); present {
			h.shells.observe(name, event)
			if movesCheck(event) {
				h.syncCheck(name)
			}
		}
		publish(event)
	}
}

func (h *hub) currentName(incarnation string) (string, bool) {
	var name string
	present := h.st.WhileSessionPresent(incarnation, func(current string) { name = current })
	return name, present
}

func (h *hub) syncCheck(session string) {
	check, ok := h.shells.check(session)
	if !ok {
		h.st.ClearCheckRun(session)
		return
	}
	h.st.SetCheckRun(session, state.CheckRun{Command: check.Command, State: string(check.State)})
}
