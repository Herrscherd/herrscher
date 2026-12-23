package host

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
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
	if got := CapabilityEnvPair(nil, nil, nil); got != "" {
		t.Fatalf("no commands must produce no env pair, got %q", got)
	}
	specs := []contracts.Spec{{Path: []string{"memory", "restore"}}}
	mounted := func([]string) authz.Verb {
		return authz.Verb{Path: []string{"memory", "restore"}, Rule: authz.Rule{Mounted: true, Role: contracts.RoleMember, Level: contracts.LevelWrite, Sessions: contracts.SessionAll}}
	}
	pair := CapabilityEnvPair(specs, mounted, nil)
	if !strings.HasPrefix(pair, EnvCapabilities+"=") || !strings.Contains(pair, "memory: restore") {
		t.Fatalf("env pair: %q", pair)
	}
}

func TestTheCapabilityBlockOnlyPromisesWhatASessionMayRun(t *testing.T) {
	specs := []contracts.Spec{
		{Path: []string{"session", "send"}},
		{Path: []string{"session", "close"}},
		{Path: []string{"approve", "rule"}},
		{Path: []string{"role", "grant"}},
		{Path: []string{"chat", "channel", "read"}, Access: testAccess(contracts.ResourceConnection, contracts.LevelRead)},
		{Path: []string{"record", "read"}, Access: testAccess(contracts.ResourceFolder, contracts.LevelRead)},
		{Path: []string{"record", "write"}, Access: testAccess(contracts.ResourceFolder, contracts.LevelWrite)},
		{Path: []string{"record", "grant"}, Access: testAccess(contracts.ResourceFolder, contracts.LevelAdmin)},
	}
	rule := func(path []string) authz.Rule {
		switch strings.Join(path, " ") {
		case "record read":
			return authz.Rule{Mounted: true, Role: contracts.RoleViewer, Sessions: contracts.SessionReads, Stewards: contracts.SessionAll, Level: contracts.LevelRead}
		case "record write":
			return authz.Rule{Mounted: true, Role: contracts.RoleOperator, Sessions: contracts.SessionAsks, Stewards: contracts.SessionAsks, Level: contracts.LevelWrite}
		case "record grant":
			return authz.Rule{Mounted: true, Role: contracts.RoleOperator, Sessions: contracts.SessionNever, Stewards: contracts.SessionNever, Level: contracts.LevelAdmin}
		}
		return authz.Rule{}
	}
	pair := CapabilityEnvPair(specs, mountedSessionVerbOf(t, withRules(specVerbs(specs, nil), rule), verbSend), func(family string) bool { return family == "chat" })
	for _, promised := range []string{"send", "chat: channel read", "record: read"} {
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
	specs := []contracts.Spec{
		{Path: []string{"chat", "channel", "read"}, Access: testAccess(contracts.ResourceConnection, contracts.LevelRead)},
		{Path: []string{"chat", "channel", "post"}, Access: testAccess(contracts.ResourceConnection, contracts.LevelSend)},
	}
	contributed := func(family string) bool { return family == "chat" }
	readOnly := func(path []string) bool { return strings.Join(path, " ") == "chat channel read" }
	asked := CapabilityEnvPair(specs, specVerbs(specs, asksPluginWrites(pluginWritesAsk, contributed, readOnly)), contributed)
	if !strings.Contains(asked, "chat: channel read") || strings.Contains(asked, "post") {
		t.Fatalf("under ask the block = %q, want the read promised and the post left out", asked)
	}
	allowed := CapabilityEnvPair(specs, specVerbs(specs, asksPluginWrites(pluginWritesAllow, contributed, readOnly)), contributed)
	if !strings.Contains(allowed, "chat: channel post") {
		t.Fatalf("under allow the block = %q, want the post promised", allowed)
	}
}

func TestTheCapabilityBlockLeavesOutAPluginVerbWithNoDeclaration(t *testing.T) {
	specs := []contracts.Spec{
		{Path: []string{"chat", "channel", "read"}, Access: testAccess(contracts.ResourceConnection, contracts.LevelRead)},
		{Path: []string{"chat", "channel", "pin"}},
	}
	contributed := func(family string) bool { return family == "chat" }
	pair := CapabilityEnvPair(specs, specVerbs(specs, nil), contributed)
	if !strings.Contains(pair, "chat: channel read") || strings.Contains(pair, "pin") {
		t.Fatalf("block = %q, want the declared read promised and the undeclared pin left out", pair)
	}
}

func specVerbs(specs []contracts.Spec, asks askPluginWrites) func(path []string) authz.Verb {
	return func(path []string) authz.Verb {
		verb := authz.Verb{Path: path}
		for _, spec := range specs {
			if slices.Equal(spec.Path, path) {
				verb.Access = spec.Access
			}
		}
		if asks != nil {
			verb = withPluginWrites(verb, asks)
		}
		return verb
	}
}

func withRules(verbOf func(path []string) authz.Verb, rule func(path []string) authz.Rule) func(path []string) authz.Verb {
	return func(path []string) authz.Verb {
		verb := verbOf(path)
		verb.Rule = rule(path)
		return verb
	}
}

func testAccess(resource contracts.Resource, level contracts.Level) *contracts.Access {
	return &contracts.Access{Resource: resource, Level: level}
}
