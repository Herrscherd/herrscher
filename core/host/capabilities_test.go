package host

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestCapabilitySummaryGroupsByFamily(t *testing.T) {
	got := CapabilitySummary([]contracts.Spec{
		{Path: []string{"session", "list"}},
		{Path: []string{"gateway", "channel", "read"}},
		{Path: []string{"session", "close"}},
		{Path: []string{"commands"}},
	})
	want := "  commands\n  gateway: channel read\n  session: close, list"
	if got != want {
		t.Fatalf("summary:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestCapabilitySummaryHasNoDanglingSeparator(t *testing.T) {
	got := CapabilitySummary([]contracts.Spec{
		{Path: []string{"update"}},
		{Path: []string{"plugin"}},
		{Path: []string{"plugin", "list"}},
	})
	want := "  plugin: list\n  update"
	if got != want {
		t.Fatalf("summary:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestCapabilitySummaryIsStable(t *testing.T) {
	specs := []contracts.Spec{
		{Path: []string{"memory", "search"}},
		{Path: []string{"agent", "list"}},
		{Path: []string{"memory", "record"}},
	}
	first := CapabilitySummary(specs)
	for range 5 {
		if got := CapabilitySummary(specs); got != first {
			t.Fatalf("summary must not vary between calls:\n%s\n%s", first, got)
		}
	}
}

func TestCapabilityEnvPairEmptyWithoutCommands(t *testing.T) {
	if got := CapabilityEnvPair(nil, nil); got != "" {
		t.Fatalf("no commands must produce no env pair, got %q", got)
	}
	specs := []contracts.Spec{{Path: []string{"memory", "restore"}}}
	mounted := func([]string) authz.Verb {
		return authz.Verb{Path: []string{"memory", "restore"}, Rule: authz.Rule{Role: contracts.RoleMember, Level: contracts.LevelWrite, Sessions: contracts.SessionAll}}
	}
	pair := CapabilityEnvPair(specs, mounted)
	if !strings.HasPrefix(pair, EnvCapabilities+"=") || !strings.Contains(pair, "memory: restore") {
		t.Fatalf("env pair: %q", pair)
	}
}

func TestTheCapabilityBlockOnlyPromisesWhatASessionMayRun(t *testing.T) {
	reg := operatorRegistryForTest(t)
	mountPluginLeaves(
		t, reg, "chat", "channel",
		pluginLeaf(t, "read", contracts.EffectRead),
	)
	mountPluginLeaves(
		t, reg, "record", "entry",
		pluginLeaf(t, "read", contracts.EffectRead).Sessions(contracts.SessionReads),
		pluginLeaf(t, "write", contracts.EffectWrite).Sessions(contracts.SessionAsks),
		pluginLeaf(t, "grant", contracts.EffectAdmin),
	)
	specs := []contracts.Spec{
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
	pair := CapabilityEnvPair(specs, reg.Index().Verb)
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
	specs := []contracts.Spec{{Path: []string{"chat", "channel", "read"}}, {Path: []string{"chat", "channel", "post"}}}
	blockUnder := func(policy config.PluginWrites) string {
		return CapabilityEnvPair(specs, func(path []string) authz.Verb { return withPluginWrites(reg.Index().Verb(path), policy) })
	}
	if asked := blockUnder(config.PluginWritesAsk); !strings.Contains(asked, "chat: channel read") || strings.Contains(asked, "post") {
		t.Fatalf("under ask the block = %q, want the read promised and the post left out", asked)
	}
	if allowed := blockUnder(config.PluginWritesAllow); !strings.Contains(allowed, "chat: channel post") {
		t.Fatalf("under allow the block = %q, want the post promised", allowed)
	}
}

func pluginLeaf(t *testing.T, name string, effect contracts.Effect) contracts.LeafNode {
	t.Helper()
	return contracts.Leaf(mustName(t, name), effect, keyedRun).Access(contracts.ResourceConnection)
}

func mountPluginLeaves(t *testing.T, reg *cli.Registry, family, group string, leaves ...contracts.LeafNode) {
	t.Helper()
	node := contracts.Family(mustName(t, family), contracts.RoleOperator, contracts.Group(mustName(t, group), leaves...))
	if err := reg.Mount(contracts.PluginRoot(), node); err != nil {
		t.Fatal(err)
	}
}
