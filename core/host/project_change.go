package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

type projectChanges struct {
	notices *sessionNotices
	tell    func(session string, notice contracts.Notice)
	relay   func(session string, event contracts.Event)
}

func (c projectChanges) ProjectChanged(session, project string, notice contracts.Notice) {
	event := contracts.Event{T: eventwire.EventProject, Project: project, Notice: &notice}
	c.notices.emit(session, event)
	if c.tell != nil {
		c.tell(session, notice)
	}
	if c.relay != nil {
		c.relay(session, event)
	}
}
