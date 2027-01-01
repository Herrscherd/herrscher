package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/handover/handovercmd"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
)

func plain(res contracts.Result, err error) (string, error) {
	return cli.Render(clitext.NewMessages(), res, err, false, i18n.English)
}

type sessionLeafRunner struct {
	reg  *cli.Registry
	verb string
}

func (r sessionLeafRunner) Run(ctx context.Context, input command.Input) (contracts.Result, error) {
	return r.reg.Run(ctx, []string{nsSession, r.verb}, input)
}

func sessionLeafFor(verb string, leaves ...command.Command) sessionLeafRunner {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, leaves...); err != nil {
		panic(err)
	}
	return sessionLeafRunner{reg: reg, verb: verb}
}

func testSessionLeafNames() func(string) command.Name {
	var failures []error
	return sessionLeafNames(&failures)
}

func sessionAuthzLeaf(verb string) (command.Command, bool) {
	leaf, ok := productionSessionLeaves()[verb]
	return leaf, ok
}

func productionSessionLeaves() map[string]command.Command {
	names := testSessionLeafNames()
	sessions := idleTable()
	follows := sessioncmd.Follows(names, sessioncmd.FollowNeeds{})
	shown := sessioncmd.BoardCommands(names, sessioncmd.BoardNeeds{})
	seen := shown[len(shown)-1]
	return map[string]command.Command{
		verbSeed:   sessioncmd.Seed(names, sessioncmd.SeedNeeds{Limit: oneShotLimit}),
		verbSend:   sessionSendLeaf(names, sessions),
		verbPick:   sessionPickLeaf(names, clitext.NewMessages(), fixedLanguage(i18n.English), nil, nil, sessions),
		"seen":     seen,
		"watch":    sessioncmd.Watch(names, sessioncmd.WatchNeeds{}),
		"follow":   follows[0],
		"unfollow": follows[1],
		"handoff":  handovercmd.Leaf(names, handovercmd.Needs{Limit: handoffLimit}),
	}
}

func mountedAccess(reg *cli.Registry, path ...string) *contracts.Access {
	facts, _ := reg.Index().Mounted(path)
	return accessOf(facts)
}

func accessOf(facts command.Facts) *contracts.Access {
	if facts.Resource == "" {
		return nil
	}
	return &contracts.Access{Resource: facts.Resource, Level: facts.Effect.Level()}
}

func mountTestFamily(t *testing.T, reg *cli.Registry, family string, commands ...command.Command) {
	t.Helper()
	if err := reg.Mount(command.Native(), command.Family(mustName(t, family), contracts.RoleOperator, commands...)); err != nil {
		t.Fatal(err)
	}
}
