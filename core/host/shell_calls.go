package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/session/openshells"
)

func (h *hub) shellTap(session, incarnation string) func(contracts.Event) {
	publish := eventTap(h.sessions.notices.Publish, session)
	return func(event contracts.Event) {
		if openshells.Follows(event) {
			h.followShells(incarnation, event)
		}
		publish(event)
	}
}

func (h *hub) followShells(incarnation string, event contracts.Event) {
	var name string
	present := h.st.WhileSessionPresent(incarnation, func(current string) {
		name = current
		h.shells.Observe(current, event)
	})
	if present {
		h.syncCheck(name)
	}
}

func (h *hub) syncCheck(session string) {
	check, ok := h.shells.Check(session)
	if !ok {
		h.st.ClearCheckRun(session)
		return
	}
	h.st.SetCheckRun(session, localreview.Check{Command: check.Command, State: string(check.State)})
}
