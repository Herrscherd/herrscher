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
	if event.T == eventwire.EventReply && event.Done {
		delete(o.sessions, session)
		delete(o.checks, session)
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

func (h *hub) shellTap(session string) func(contracts.Event) {
	publish := eventTap(h.eventPublisher, session)
	if publish == nil {
		return nil
	}
	return func(event contracts.Event) {
		h.shells.observe(session, event)
		h.syncCheck(session)
		publish(event)
	}
}

func (h *hub) syncCheck(session string) {
	check, ok := h.shells.check(session)
	if !ok {
		h.st.ClearCheckRun(session)
		return
	}
	h.st.SetCheckRun(session, state.CheckRun{Command: check.Command, State: string(check.State)})
}
