package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type countedForge struct {
	fake   forgefake.Fake
	opened int
}

func (c *countedForge) open(context.Context, contracts.ForgeHost, forge.Credentials) (forge.Forge, error) {
	c.opened++
	return &c.fake, nil
}

func deskRegistry(t *testing.T, st *state.State, needs sessionforge.Needs, delegate sessionforge.Delegate) *cli.Registry {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	messages := clitext.NewMessages()
	reg := cli.NewRegistry(messages)
	commands, err := forgecmd.SessionCommands(forgeNeeds(messages, fixedLanguage(i18n.English), st, sessionforge.NewDesk(needs), delegate, reg))
	if err != nil {
		t.Fatal(err)
	}
	if err := mountSessionFamily(reg, commands...); err != nil {
		t.Fatal(err)
	}
	return reg
}

func gatedRegistry(t *testing.T, st *state.State, gate repositoryGate, client *countedForge) *cli.Registry {
	t.Helper()
	needs := sessionforgetest.Needs(st, &client.fake)
	needs.Credentials = callerCredentials{store: st, gate: gate}.forRepository
	needs.Open = client.open
	return deskRegistry(t, st, needs, nil)
}

func openPullForge(t *testing.T) *countedForge {
	t.Helper()
	return &countedForge{fake: forgefake.Fake{Pull: forgefake.OpenPull(t)}}
}

func openPullState(t *testing.T, dir string) *state.State {
	t.Helper()
	return sessionforgetest.StateWith(t, &state.Session{Dir: dir, PullRequest: forgefake.Number, PullRequestState: contracts.PullRequestOpen})
}

func dispatchPR(ctx context.Context, t *testing.T, reg *cli.Registry, args ...string) error {
	t.Helper()
	_, err := reg.Dispatch(ctx, append([]string{nsSession, "pr"}, args...))
	return err
}
