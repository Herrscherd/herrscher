package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func leavesOf(t *testing.T, nodes ...contracts.TreeNode) []contracts.Facts {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	for _, node := range nodes {
		if err := reg.Mount(contracts.Native(), node); err != nil {
			t.Fatal(err)
		}
	}
	return reg.Index().Leaves()
}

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
	return map[string]contracts.Command{
		verbSeed:    seedLeaf(names, nil, nil, RuntimeLayout{}, "", nil, nil, usageLedger{}),
		verbSend:    sessionSendLeaf(names, nil),
		verbPick:    sessionPickLeaf(names, clitext.NewMessages(), fixedLanguage(i18n.English), nil, nil, nil),
		verbSeen:    sessionSeenLeaf(names, newSeenTable(time.Now())),
		verbWatch:   sessionWatchLeaf(names(verbWatch), cli.ParseOnly),
		"follow":    sessionFollowLeaf(names, nil, nil, nil),
		"unfollow":  sessionUnfollowLeaf(names, nil, nil, nil),
		verbHandoff: sessionHandoffLeaf(names, handoffDeps{}),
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
