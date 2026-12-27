package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
)

type projectChanges struct {
	notices *noticefeed.Feed
	tell    func(session string, notice contracts.Notice)
	relay   func(session string, event contracts.Event)
}

func (c projectChanges) ProjectChanged(session, project string, notice contracts.Notice) {
	c.notices.Publish(session, contracts.Event{T: eventwire.EventProject, Project: project, Notice: &notice})
	if c.tell != nil {
		c.tell(session, notice)
	}
	if c.relay != nil {
		c.relay(session, contracts.Event{T: eventwire.EventProject, Project: project})
	}
}
