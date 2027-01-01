package host

import (
	"context"
	"io"
	"path/filepath"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type lifecycleAssembly struct {
	messages   *clitext.Messages
	options    Options
	store      *state.State
	sessions   *sessionTable
	supervisor sessionstore.Supervisor
	hosts      machineHosts
	agents     *agent.Store
	folders    *provision.Desk
	folds      *transcripts.Cache
	forge      *sessionforge.Desk
	homes      *home.Desk
	places     *workplace.Desk
	launches   *launch.Chooser
	notices    lifecycle.Notices
	warnings   io.Writer
}

type machineHosts interface {
	sessionstore.Hosts
	sessionstore.HostChecker
}

func newLifecycleDesk(ctx context.Context, assembly lifecycleAssembly) *lifecycle.Desk {
	log, lang := operatorLogger(assembly.warnings), assembly.options.live.Get
	records := sessionstore.Records{Store: assembly.store, Writes: persistTracker{persists: assembly.sessions.persists}}
	files := sessionstore.Files{Records: records, Folder: filepath.Dir(assembly.options.StatePath), Folds: assembly.folds, Now: time.Now, Log: log}
	owned := sessionstore.Projects{
		Records: records,
		Hosts:   assembly.hosts,
		Explain: func(err error) error { return projects.Explain(assembly.messages, lang(), err) },
	}
	return lifecycle.New(lifecycle.Needs{
		Sessions:         records,
		Register:         sessionstore.Register{Files: files},
		Pauses:           records,
		Settings:         records,
		Memberships:      owned,
		Traces:           sessionstore.Traces{Files: files},
		Claims:           sessionClaims{table: assembly.sessions},
		Courier:          courierOf(assembly.sessions),
		PlanRetirement:   sessionRetirement(assembly.forge, assembly.store, assembly.messages, lang),
		RetireProjection: skillProjectionRetirer(assembly.options.StatePath),
		ProjectChanged:   projectChangesOf(ctx, assembly.sessions).ProjectChanged,
		Agents:           sessionstore.Agents{Profiles: assembly.agents},
		Projects:         owned,
		Rooms:            sessionstore.Rooms{Records: records, Hosts: assembly.hosts},
		Processes:        sessionstore.Processes{Store: assembly.store, Supervisor: assembly.supervisor},
		Approvals:        approval.Gates(ungatedBackend),
		Folders:          sessionstore.Folders{Desk: assembly.folders},
		Notices:          assembly.notices,
		Homes:            assembly.homes,
		Places:           assembly.places,
		Launches:         assembly.launches,
		DefaultGateways:  defaultGatewaysOf(assembly),
		Language:         lang,
		Now:              time.Now,
		Log:              log,
	})
}

func newLifecycleNeeds(messages *clitext.Messages, lang languageSource, desk *lifecycle.Desk) sessioncmd.LifecycleNeeds {
	return sessioncmd.LifecycleNeeds{Messages: messages, Language: lang, Desk: desk, WriteLimit: provision.OperationTimeout}
}

func courierOf(sessions *sessionTable) lifecycle.Courier {
	return lifecycle.Courier{Seed: sessions.attemptSeeder(), Refuse: sessions.refuser(), After: time.After}
}

func resumedWorkdirClaim(desk *lifecycle.Desk) func(session state.Session) (func(), error) {
	return func(session state.Session) (func(), error) { return desk.Reserve(sessionstore.SessionOf(session)) }
}

func projectChangesOf(ctx context.Context, sessions *sessionTable) projectChanges {
	return projectChanges{
		notices: sessions.notices,
		tell:    func(session string, notice contracts.Notice) { sessions.Tell(ctx, session, notice) },
		relay:   func(session string, event contracts.Event) { sessions.Relay(ctx, session, event) },
	}
}

type sessionClaims struct {
	table *sessionTable
}

func (c sessionClaims) Turn(session string) (func(), bool) {
	return c.table.ClaimTurnSlot(session)
}

func (c sessionClaims) Start(session string) (func(), bool) {
	return c.table.BeginStart(session)
}

func defaultGatewaysOf(assembly lifecycleAssembly) func() []string {
	return func() []string {
		chosen, saved := assembly.store.DefaultGatewaySurfaces()
		if !saved {
			return assembly.options.DefaultGateways
		}
		return pluggedOnly(chosen, kindsOf(assembly.sessions.gateways))
	}
}

func pluggedOnly(names, plugged []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !slices.Contains(plugged, name) })
}
