package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

type projectChanges struct {
	notices *sessionNotices
	tell    func(session string, notice contracts.Notice)
}

func (c projectChanges) ProjectChanged(session, project string, notice contracts.Notice) {
	c.notices.emit(session, contracts.Event{T: eventwire.EventProject, Project: project, Notice: &notice})
	if c.tell != nil {
		c.tell(session, notice)
	}
}
