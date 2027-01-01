package host

import (
	"slices"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/agent/botdoor"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
)

func newBotDoor(door *frontDoor, needs hubNeeds) *botdoor.Door {
	if needs.agents == nil {
		return nil
	}
	store := needs.store
	return botdoor.New(botdoor.Needs{
		Rules:    needs.agents,
		Voices:   needs.voices,
		People:   func() botdoor.People { return door.gate() },
		FromChat: admission.FromChat,
		AgentOf: func(name string) string {
			session, _ := store.FindSession(name)
			return session.Agent
		},
		IsOperator: func(identity string) bool {
			person, linked := store.PersonOf(identity)
			return linked && person == authz.LocalPersonID
		},
		SpentToday: func(agentName, gateway string) (float64, error) {
			return usagefeed.SpentToday(needs.partDir, func(session string) bool { return botOwnsSession(store, session, agentName, gateway) })
		},
	})
}

func botOwnsSession(store *state.State, sessionName, agentName, gateway string) bool {
	session, found := store.FindSession(sessionName)
	return found && session.Agent == agentName && slices.Contains(session.Gateways, gateway)
}

func botPending(store *state.State, approvals *approvaldesk.Desk, agentName, gateway string) int {
	if approvals == nil {
		return 0
	}
	pending := 0
	waiting := approvals.Waiting()
	for index := range waiting {
		if botOwnsSession(store, waiting[index].Session, agentName, gateway) {
			pending++
		}
	}
	return pending
}

func botDeskOf(deps []Deps, kind string) (gateway.BotDesk, bool) {
	for index := range deps {
		if deps[index].Gateway != nil && deps[index].Gateway.Manifest().Kind == kind {
			return gateway.BotDeskOf(deps[index].Gateway)
		}
	}
	return nil, false
}
