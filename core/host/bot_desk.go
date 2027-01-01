package host

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/botdoor"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
)

func newBotDoor(door *frontDoor, needs hubNeeds) *botdoor.Door {
	if needs.agents == nil {
		return nil
	}
	store := needs.store
	gates := approval.Gates(ungatedBackend)
	return botdoor.New(botdoor.Needs{
		Rules:    needs.agents,
		Voices:   needs.voices,
		People:   func() botdoor.People { return door.gate() },
		FromChat: admission.FromChat,
		AgentOf: func(name string) string {
			session, _ := store.FindSession(name)
			return session.Agent
		},
		ReadsOnly: func(name string) bool {
			session, found := store.FindSession(name)
			if !found {
				return false
			}
			mode, known := approval.ParseMode(session.Approvals)
			return known && mode == approval.ModePlan && gates.Gated(session.Vendor)
		},
		Opens: func(ctx context.Context, agentName string) (botdoor.Opening, error) {
			runtime, err := needs.foresee(ctx, launch.Wish{Agent: agentName})
			return botdoor.Opening{Agent: runtime.Agent, HoldsReading: gates.Gated(runtime.Vendor)}, err
		},
		Visible: func(agentName string, principal authz.Principal) bool {
			return visibleTo(store, needs.agents, needs.log, agentName, principal)
		},
		IsOperator: func(identity string) bool {
			person, linked := store.PersonOf(identity)
			return linked && person == authz.LocalPersonID
		},
		SpentToday: func(agentName, kind string) (float64, error) {
			return usagefeed.SpentToday(needs.partDir, func(session string) bool { return botOwnsSession(store, session, agentName, kind) })
		},
	})
}

func visibleTo(store *state.State, agents *agent.Store, log *slog.Logger, agentName string, principal authz.Principal) bool {
	actor, err := store.ActorOfPrincipal(principal.ID)
	if err != nil {
		actor = authz.Actor{}
	}
	return agent.Gate{Profiles: agents, Belongs: memberOf(store), Log: log}.Require(actor.Person, agentName) == nil
}

func botOwnsSession(store *state.State, sessionName, agentName, kind string) bool {
	session, found := store.FindSession(sessionName)
	return found && ownsBot(&session, agentName, kind)
}

func ownsBot(session *state.Session, agentName, kind string) bool {
	return session.Agent == agentName && slices.Contains(session.Gateways, kind)
}

func runningSessionOf(store *state.State, sessions *sessionTable) agent.RunningSession {
	if store == nil || sessions == nil {
		return nil
	}
	return func(agentName, kind string) (string, bool) {
		return runningDesignation(store.SnapshotSessions(), agentName, kind, sessions.turnStart)
	}
}

func (t *sessionTable) turnStart(name string) (time.Time, bool) {
	if !t.Working(name) {
		return time.Time{}, false
	}
	return t.TurnStartedAt(name)
}

func runningDesignation(sessions []state.Session, agentName, kind string, turnStart func(name string) (time.Time, bool)) (string, bool) {
	var chosen *state.Session
	var chosenAt time.Time
	for index := range sessions {
		session := &sessions[index]
		if !ownsBot(session, agentName, kind) {
			continue
		}
		started, running := turnStart(session.Name)
		if !running {
			continue
		}
		if chosen == nil || startsBefore(started, session.Name, chosenAt, chosen.Name) {
			chosen, chosenAt = session, started
		}
	}
	if chosen == nil {
		return "", false
	}
	return designationOf(chosen), true
}

func startsBefore(started time.Time, name string, otherStarted time.Time, otherName string) bool {
	if !started.Equal(otherStarted) {
		return started.Before(otherStarted)
	}
	return name < otherName
}

func designationOf(session *state.Session) string {
	if session.Title != "" {
		return session.Title
	}
	return session.Name
}

func botPending(store *state.State, approvals *approvaldesk.Desk, agentName, kind string) int {
	if approvals == nil {
		return 0
	}
	pending := 0
	waiting := approvals.Waiting()
	for index := range waiting {
		if botOwnsSession(store, waiting[index].Session, agentName, kind) {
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
