package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

func (r sessionLeafRunner) Run(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return r.reg.Run(ctx, []string{nsSession, r.verb}, input)
}

func sessionLeafFor(verb string, leaves ...contracts.Command) sessionLeafRunner {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, leaves...); err != nil {
		panic(err)
	}
	return sessionLeafRunner{reg: reg, verb: verb}
}

func testSessionLeafNames() func(string) contracts.Name {
	var failures []error
	return sessionLeafNames(&failures)
}

func sessionAuthzLeaf(verb string) (contracts.Command, bool) {
	leaf, ok := productionSessionLeaves()[verb]
	return leaf, ok
}

func productionSessionLeaves() map[string]contracts.Command {
	names := testSessionLeafNames()
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	follows := sessioncmd.Follows(names, sessioncmd.FollowNeeds{})
	shown := sessioncmd.BoardCommands(names, sessioncmd.BoardNeeds{})
	seen := shown[len(shown)-1]
	return map[string]contracts.Command{
		verbSeed:   seedLeaf(names, nil, nil, RuntimeLayout{}, "", nil, nil, usageLedger{}),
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

func accessOf(facts contracts.Facts) *contracts.Access {
	if facts.Resource == "" {
		return nil
	}
	return &contracts.Access{Resource: facts.Resource, Level: facts.Effect.Level()}
}

func mountTestFamily(t *testing.T, reg *cli.Registry, family string, commands ...contracts.Command) {
	t.Helper()
	if err := reg.Mount(contracts.Native(), contracts.Family(mustName(t, family), contracts.RoleOperator, commands...)); err != nil {
		t.Fatal(err)
	}
}
