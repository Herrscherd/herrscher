package host

import (
	"context"
	"errors"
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
		Agents:           agentProfiles{agents: assembly.agents},
		Projects:         owned,
		Rooms:            sessionstore.Rooms{Records: records, Hosts: assembly.hosts},
		Processes:        sessionstore.Processes{Store: assembly.store, Supervisor: assembly.supervisor},
		Approvals:        approval.Gates(ungatedBackend),
		Folders:          sessionFolders{desk: assembly.folders},
		Notices:          assembly.notices,
		Homes:            assembly.homes,
		Places:           assembly.places,
		Launches:         assembly.launches,
		DefaultGateways:  assembly.options.DefaultGateways,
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

type agentProfiles struct {
	agents *agent.Store
}

func (p agentProfiles) Profile(name string) (lifecycle.Profile, bool) {
	known, found := p.agents.Get(name)
	return profileOf(known), found
}

func profileOf(known agent.Agent) lifecycle.Profile {
	return lifecycle.Profile{Host: known.Host, Backend: known.Backend, Cmd: known.Cmd, SessionCost: known.SessionCostBudget}
}

type sessionFolders struct {
	desk *provision.Desk
}

func (f sessionFolders) Provision(ctx context.Context, asked lifecycle.Provisioning) (lifecycle.Provisioned, error) {
	outcome, err := f.desk.Provision(ctx, provision.Request{
		Session: provision.Session{
			Name:     asked.Session,
			Agent:    asked.Agent,
			Parent:   asked.Parent,
			Host:     asked.Host,
			Folder:   asked.Folder,
			Language: asked.Language,
		},
		AsksApprovals: asked.AsksApprovals,
		Launch: func(ctx context.Context, profile agent.Agent) (provision.Launch, error) {
			launched, launchErr := asked.Launch(ctx, profileOf(profile))
			return provision.Launch(launched), launchErr
		},
	})
	selection := outcome.Selection
	servers := lifecycle.ServerChoice{Applied: selection.Applied, Role: selection.Role, Kept: selection.Kept, Dropped: selection.Dropped}
	return lifecycle.Provisioned{Servers: servers, HookErr: outcome.HookErr}, err
}

func (f sessionFolders) Refresh(ctx context.Context, session string) error {
	err := f.desk.Refresh(ctx, session)
	if agent.IsFileRefusal(err) {
		return &unwrittenFolderError{kind: lifecycle.ErrFileRefused, cause: err}
	}
	if _, undeclared := errors.AsType[*agent.UnknownBackendError](err); undeclared {
		return &unwrittenFolderError{kind: lifecycle.ErrBackendUndeclared, cause: err}
	}
	return err
}

type unwrittenFolderError struct {
	kind  error
	cause error
}

func (e *unwrittenFolderError) Error() string {
	return e.cause.Error()
}

func (e *unwrittenFolderError) Unwrap() []error {
	return []error{e.kind, e.cause}
}
