package host

import (
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

type openShell struct {
	id      string
	command string
}

type openShells struct {
	mu       sync.Mutex
	sessions map[string][]openShell
}

func (o *openShells) observe(session string, event contracts.Event) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if event.T == eventwire.EventReply && event.Done {
		delete(o.sessions, session)
		return
	}
	if event.ToolCall == nil {
		return
	}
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

func (o *openShells) take(session string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	running := o.sessions[session]
	delete(o.sessions, session)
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
		publish(event)
	}
}
