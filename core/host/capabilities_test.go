package host

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/access/pluginwrites"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestTheCapabilityBlockOnlyPromisesWhatASessionMayRun(t *testing.T) {
	reg := operatorRegistryForTest(t)
	mountPluginLeaves(
		t, reg, "chat", "channel",
		pluginLeaf(t, "read", contracts.EffectRead),
	)
	mountPluginLeaves(
		t, reg, "record", "entry",
		pluginLeaf(t, "read", contracts.EffectRead).Sessions(command.SessionReads),
		pluginLeaf(t, "write", contracts.EffectWrite).Sessions(command.SessionAsks),
		pluginLeaf(t, "grant", contracts.EffectAdmin),
	)
	specs := []command.Spec{
		{Path: []string{"session", "send"}},
		{Path: []string{"session", "close"}},
		{Path: []string{"approve", "rule"}},
		{Path: []string{"role", "grant"}},
		{Path: []string{"chat", "channel", "read"}},
		{Path: []string{"record", "entry", "read"}},
		{Path: []string{"record", "entry", "write"}},
		{Path: []string{"record", "entry", "grant"}},
	}
	for _, spec := range specs {
		if _, mounted := reg.Index().Mounted(spec.Path); !mounted {
			t.Fatalf("%v is not mounted, the block would leave it out for that reason alone", spec.Path)
		}
	}
	pair := agentlaunch.CapabilityEnvPair(specs, reg.Index().Verb)
	for _, promised := range []string{"send", "chat: channel read", "record: entry read"} {
		if !strings.Contains(pair, promised) {
			t.Fatalf("block must promise %q: %s", promised, pair)
		}
	}
	for _, refused := range []string{"close", "rule", "grant", "write"} {
		if strings.Contains(pair, refused) {
			t.Fatalf("block promises %q, which a session may not run: %s", refused, pair)
		}
	}
}

func TestUnderAskTheCapabilityBlockPromisesThePluginReadsAlone(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	mountPluginLeaves(
		t, reg, "chat", "channel",
		pluginLeaf(t, "read", contracts.EffectRead),
		pluginLeaf(t, "post", contracts.EffectSend),
	)
	specs := []command.Spec{{Path: []string{"chat", "channel", "read"}}, {Path: []string{"chat", "channel", "post"}}}
	blockUnder := func(policy config.PluginWrites) string {
		return agentlaunch.CapabilityEnvPair(specs, func(path []string) authz.Verb { return pluginwrites.Apply(reg.Index().Verb(path), policy) })
	}
	if asked := blockUnder(config.PluginWritesAsk); !strings.Contains(asked, "chat: channel read") || strings.Contains(asked, "post") {
		t.Fatalf("under ask the block = %q, want the read promised and the post left out", asked)
	}
	if allowed := blockUnder(config.PluginWritesAllow); !strings.Contains(allowed, "chat: channel post") {
		t.Fatalf("under allow the block = %q, want the post promised", allowed)
	}
}

func pluginLeaf(t *testing.T, name string, effect contracts.Effect) command.LeafNode {
	t.Helper()
	return command.Leaf(mustName(t, name), effect, keyedRun).Access(contracts.ResourceConnection)
}

func mountPluginLeaves(t *testing.T, reg *cli.Registry, family, group string, leaves ...command.LeafNode) {
	t.Helper()
	node := command.Family(mustName(t, family), contracts.RoleOperator, command.Group(mustName(t, group), leaves...))
	if err := reg.Mount(command.PluginRoot(), node); err != nil {
		t.Fatal(err)
	}
}
