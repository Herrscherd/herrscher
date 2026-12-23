package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func mustCmd(cmd contracts.Cmd, err error) contracts.Cmd {
	if err != nil {
		panic(err)
	}
	return cmd
}

func mountedCmds(t *testing.T, nodes ...contracts.TreeNode) []contracts.Cmd {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	for _, node := range nodes {
		if err := reg.Mount(contracts.Native(), node); err != nil {
			t.Fatal(err)
		}
	}
	return reg.Commands()
}

func mustCmds(cmds []contracts.Cmd, err error) []contracts.Cmd {
	if err != nil {
		panic(err)
	}
	return cmds
}

func registerVerbs(reg *cli.Registry, cmds ...contracts.Cmd) error {
	for index := range cmds {
		if err := reg.Add(cmds[index]); err != nil {
			return err
		}
	}
	return nil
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
		"follow":    sessionFollowLeaf(names, nil, nil, nil),
		"unfollow":  sessionUnfollowLeaf(names, nil, nil, nil),
		verbHandoff: sessionHandoffLeaf(names, handoffDeps{}),
	}
}

func mountedSessionVerbOf(t *testing.T, fallback func([]string) authz.Verb, verbs ...string) func([]string) authz.Verb {
	t.Helper()
	var leaves []contracts.Command
	for _, verb := range verbs {
		leaf, ok := sessionAuthzLeaf(verb)
		if !ok {
			t.Fatalf("no production leaf for session %s", verb)
		}
		leaves = append(leaves, leaf)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, leaves...); err != nil {
		t.Fatal(err)
	}
	index := reg.Index()
	return func(path []string) authz.Verb {
		if _, mounted := index.Mounted(path); mounted {
			return index.Verb(path)
		}
		return fallback(path)
	}
}

func mountTestFamily(t *testing.T, reg *cli.Registry, family string, commands ...contracts.Command) {
	t.Helper()
	if err := reg.Mount(contracts.Native(), contracts.Family(mustName(t, family), contracts.RoleOperator, commands...)); err != nil {
		t.Fatal(err)
	}
}
