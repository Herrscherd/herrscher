package host

import (
	"context"
	"errors"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

type repositoryGate interface {
	ForgeCredentials(ctx context.Context, caller connectors.Caller, repo forge.RepoRef, effect contracts.Effect) (forge.Credentials, error)
}

type closedRepositoryGate struct{}

func (closedRepositoryGate) ForgeCredentials(context.Context, connectors.Caller, forge.RepoRef, contracts.Effect) (forge.Credentials, error) {
	return nil, connectors.ErrRepositoryRefused
}

func forgeRepositoryGate(stateFile string, store *state.State) repositoryGate {
	service, ok := forgeService(stateFile, store)
	if !ok {
		return closedRepositoryGate{}
	}
	return service
}

func forgeService(stateFile string, store *state.State) (connectors.Service, bool) {
	plugins := plugin.Default.Connectors()
	for index := range plugins {
		if plugins[index].Connector.Family() == forgeport.Family() {
			return connectionview.Service(filepath.Dir(stateFile), store, plugins[index].Connector), true
		}
	}
	return connectors.Service{}, false
}

type callerCredentials struct {
	store *state.State
	gate  repositoryGate
}

func (c callerCredentials) forRepository(ctx context.Context, repo forge.RepoRef, effect contracts.Effect) (forge.Credentials, error) {
	caller, err := connectionview.ConnectorCallers{Store: c.store}.Caller(authz.PrincipalFrom(ctx))
	if err != nil {
		return nil, err
	}
	credentials, err := c.gate.ForgeCredentials(ctx, caller, repo, effect)
	if errors.Is(err, connectors.ErrRepositoryRefused) {
		return nil, sessionforge.ErrRepositoryRefused
	}
	return credentials, err
}

func openForge(ctx context.Context, forgeHost contracts.ForgeHost, credentials forge.Credentials) (forge.Forge, error) {
	return forgeport.Open(ctx, forgeport.Family(), forgeHost, credentials)
}

func newForgeDesk(sessions *sessionTable, options Options, store *state.State, agents *agent.Store) *sessionforge.Desk {
	return sessionforge.NewDesk(sessionforge.Needs{
		Messages:     sessions.messages,
		Language:     languageOfSessions(store, options.languageSource()),
		Store:        store,
		Credentials:  callerCredentials{store: store, gate: forgeRepositoryGate(options.StatePath, store)}.forRepository,
		Open:         openForge,
		Git:          checkout.Git,
		Clock:        prwatch.SystemClock(),
		Limit:        forgeLimit,
		AccountLimit: forgeAccountLimit,
		SpawnLimit:   sessionSpawnLimit,
		Reviews:      sessions.reviews,
		Announcer:    sessions.notices,
		Duo:          duoOf(agents, options),
	})
}

func duoOf(agents *agent.Store, options Options) func() sessionforge.Duo {
	return func() sessionforge.Duo {
		duo := agent.ReadDuo(agents, operatorLogger(options.Warnings))
		return sessionforge.Duo{BeforePullRequest: duo.Moment == agent.DuoPullRequest, AfterTurn: duo.Moment == agent.DuoTurn, Reviewer: duo.Reviewer}
	}
}

func (s serving) delegateReview(ctx context.Context, request gateway.DelegateRequest, beforeSeed func(reviewer string) error) (string, error) {
	if s.coordinator == nil {
		return "", sessionforge.ErrNoCoordinator
	}
	reviewer, err := s.coordinator.DelegateRecording(ctx, request, beforeSeed)
	if _, unknown := errors.AsType[*coordination.UnknownAgentError](err); unknown {
		return "", sessionforge.ErrUnknownAgent
	}
	return reviewer, err
}

func forgeNeeds(messages *clitext.Messages, lang languageSource, store *state.State, desk *sessionforge.Desk, delegate sessionforge.Delegate, reg *cli.Registry) forgecmd.Needs {
	return forgecmd.Needs{
		Messages:        messages,
		Desk:            desk,
		Language:        languageOfSessions(store, lang),
		CallerLanguage:  lang,
		UnknownSession:  func(session string) error { return &roster.NotFoundError{Name: session} },
		Listed:          accessview.Of(store).Listed,
		Template:        func(session string) worktreerules.Template { return store.SessionWorktreeRules(session).Template() },
		ProjectTemplate: func(project string) worktreerules.Template { return store.ProjectWorktreeRules(project).Template() },
		Close: func(ctx context.Context, session string) error {
			_, err := reg.Run(lifecycle.WithoutRetirement(ctx), []string{nsSession, verbClose}, command.Input{Args: map[string]string{paramName: session}})
			return err
		},
		Clone: func(ctx context.Context, project, repository string) (string, error) {
			dir, err := worktree.LocateRepository(ctx, workplaceview.Workspaces{Store: store}, worktree.Target{Project: project, Repository: repository})
			if err != nil {
				return "", worktreecmd.Explain(messages, clitext.CallerLanguage(ctx, lang), err)
			}
			return dir, nil
		},
		Trust:      reviewTrust,
		Delegate:   delegate,
		Limit:      forgeLimit,
		SpawnLimit: sessionSpawnLimit,
	}
}
