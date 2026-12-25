package host

import (
	"context"
	"errors"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

type repositoryGate interface {
	ForgeCredentials(ctx context.Context, caller connectors.Caller, repo contracts.ForgeRepoRef, effect contracts.Effect) (contracts.ForgeCredentials, error)
}

type closedRepositoryGate struct{}

func (closedRepositoryGate) ForgeCredentials(context.Context, connectors.Caller, contracts.ForgeRepoRef, contracts.Effect) (contracts.ForgeCredentials, error) {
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
	plugins := contracts.Default.Connectors()
	for index := range plugins {
		if plugins[index].Connector.Family() == forgeport.Family() {
			return connectorService(filepath.Dir(stateFile), store, plugins[index].Connector), true
		}
	}
	return connectors.Service{}, false
}

func forgeViewer(stateFile string, store *state.State) func(ctx context.Context, host contracts.ForgeHost) (string, error) {
	service, ok := forgeService(stateFile, store)
	if !ok {
		return nil
	}
	return func(ctx context.Context, host contracts.ForgeHost) (string, error) {
		connections, err := service.ForgeConnections(ctx)
		if err != nil {
			return "", err
		}
		for index := range connections {
			if connections[index].Host != host {
				continue
			}
			client, err := openForge(ctx, host, connections[index].Credentials)
			if err != nil {
				return "", err
			}
			identity, err := client.Connection(ctx)
			return identity.Login, err
		}
		return "", nil
	}
}

type callerCredentials struct {
	store *state.State
	gate  repositoryGate
}

func (c callerCredentials) forRepository(ctx context.Context, repo contracts.ForgeRepoRef, effect contracts.Effect) (contracts.ForgeCredentials, error) {
	caller, err := connectorCallerOf(c.store, authz.PrincipalFrom(ctx))
	if err != nil {
		return nil, err
	}
	credentials, err := c.gate.ForgeCredentials(ctx, caller, repo, effect)
	if errors.Is(err, connectors.ErrRepositoryRefused) {
		return nil, sessionforge.ErrRepositoryRefused
	}
	return credentials, err
}

func openForge(ctx context.Context, forgeHost contracts.ForgeHost, credentials contracts.ForgeCredentials) (contracts.Forge, error) {
	return forgeport.Open(ctx, forgeport.Family(), forgeHost, credentials)
}

func newForgeDesk(sessions *sessionTable, options Options, store *state.State, coord *coordinatorSlot) *sessionforge.Desk {
	return sessionforge.NewDesk(sessionforge.Needs{
		Messages:    sessions.messages,
		Language:    languageOfSessions(store, options.languageSource()),
		Store:       store,
		Credentials: callerCredentials{store: store, gate: forgeRepositoryGate(options.StatePath, store)}.forRepository,
		Open:        openForge,
		Viewer:      forgeViewer(options.StatePath, store),
		Git:         checkout.Git,
		Clock:       prwatch.SystemClock(),
		Limit:       forgeLimit,
		SpawnLimit:  sessionSpawnLimit,
		Reviews:     sessions.reviews,
		Announcer:   sessions.notices,
		Delegate:    coord.delegateReview,
	})
}

type recordingCoordinator interface {
	DelegateRecording(ctx context.Context, req contracts.DelegateRequest, beforeSeed func(reviewer string) error) (string, error)
}

func (s *coordinatorSlot) delegateReview(ctx context.Context, request contracts.DelegateRequest, beforeSeed func(reviewer string) error) (string, error) {
	coord, ok := s.coord.(recordingCoordinator)
	if !ok {
		return "", sessionforge.ErrNoCoordinator
	}
	reviewer, err := coord.DelegateRecording(ctx, request, beforeSeed)
	if unknown, found := errors.AsType[*UnknownError](err); found && unknown.Kind == kindAgent {
		return "", sessionforge.ErrUnknownAgent
	}
	return reviewer, err
}

func forgeNeeds(messages *clitext.Messages, lang languageSource, store *state.State, desk *sessionforge.Desk, reg *cli.Registry) forgecmd.Needs {
	return forgecmd.Needs{
		Messages:       messages,
		Desk:           desk,
		Language:       languageOfSessions(store, lang),
		CallerLanguage: lang,
		UnknownSession: func(session string) error { return &NotFoundError{Kind: kindSession, Name: session} },
		Listed:         func(ctx context.Context, session string) bool { return listedForCaller(ctx, store, session) },
		Close: func(ctx context.Context, session string) error {
			_, err := reg.Run(ctx, []string{nsSession, verbClose}, contracts.Input{Args: map[string]string{paramName: session}})
			return err
		},
		Clone: func(ctx context.Context, project, repository string) (string, error) {
			dir, err := worktree.LocateRepository(ctx, recordedWorkspaces{store: store}, worktree.Target{Project: project, Repository: repository})
			if err != nil {
				return "", worktreecmd.Explain(messages, clitext.CallerLanguage(ctx, lang), err)
			}
			return dir, nil
		},
		Trust:      reviewTrust,
		Limit:      forgeLimit,
		SpawnLimit: sessionSpawnLimit,
	}
}
