package host

import (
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
	sessions map[string]openShell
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
	if o.sessions[session].id == event.ToolCall.ID {
		delete(o.sessions, session)
	}
}

func (o *openShells) start(session string, shell openShell) {
	if o.sessions == nil {
		o.sessions = make(map[string]openShell)
	}
	o.sessions[session] = shell
}

func (o *openShells) take(session string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	command := o.sessions[session].command
	delete(o.sessions, session)
	return command
}

func (h *hub) shellTap(session string) func(contracts.Event) {
	publish := eventTap(h.eventPublisher, session)
	if publish == nil {
		return nil
	}
	return func(e contracts.Event) {
		h.shells.observe(session, e)
		publish(e)
	}
}
