package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestCapabilitySummaryGroupsByFamily(t *testing.T) {
	got := CapabilitySummary([]cli.Spec{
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
	got := CapabilitySummary([]cli.Spec{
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
	specs := []cli.Spec{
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
	pair := CapabilityEnvPair([]cli.Spec{{Path: []string{"session", "list"}}}, nil, nil)
	if !strings.HasPrefix(pair, EnvCapabilities+"=") || !strings.Contains(pair, "session: list") {
		t.Fatalf("env pair: %q", pair)
	}
}

func TestTheCapabilityBlockOnlyPromisesWhatASessionMayRun(t *testing.T) {
	pair := CapabilityEnvPair([]cli.Spec{
		{Path: []string{"session", "send"}},
		{Path: []string{"session", "close"}},
		{Path: []string{"approve", "ask"}},
		{Path: []string{"approve", "rule"}},
		{Path: []string{"role", "grant"}},
		{Path: []string{"discord", "channel", "read"}},
		{Path: []string{"drive", "read"}},
		{Path: []string{"drive", "write"}},
		{Path: []string{"drive", "grant"}},
	}, func(family string) bool { return family == "discord" }, func(path []string) authz.ConnectorClass {
		switch strings.Join(path, " ") {
		case "drive read":
			return authz.ConnectorRead
		case "drive write":
			return authz.ConnectorAsk
		case "drive grant":
			return authz.ConnectorOperatorOnly
		}
		return authz.NotConnector
	})
	for _, promised := range []string{"send", "ask", "discord: channel read", "drive: read"} {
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
	specs := []cli.Spec{
		{Path: []string{"discord", "channel", "read"}},
		{Path: []string{"discord", "channel", "post"}},
	}
	contributed := func(family string) bool { return family == "discord" }
	readOnly := func(path []string) bool { return strings.Join(path, " ") == "discord channel read" }
	asked := CapabilityEnvPair(specs, contributed, verbClasses(nil, pluginWritesAsk, contributed, readOnly))
	if !strings.Contains(asked, "discord: channel read") || strings.Contains(asked, "post") {
		t.Fatalf("under ask the block = %q, want the read promised and the post left out", asked)
	}
	allowed := CapabilityEnvPair(specs, contributed, verbClasses(nil, pluginWritesAllow, contributed, readOnly))
	if !strings.Contains(allowed, "discord: channel post") {
		t.Fatalf("under allow the block = %q, want the post promised", allowed)
	}
}

func TestTheCapabilityBlockLeavesOutAPluginVerbWithNoDeclaration(t *testing.T) {
	specs := []cli.Spec{
		{Path: []string{"discord", "channel", "read"}},
		{Path: []string{"discord", "channel", "pin"}},
	}
	contributed := func(family string) bool { return family == "discord" }
	pair := CapabilityEnvPair(specs, contributed, nil)
	if !strings.Contains(pair, "discord: channel read") || strings.Contains(pair, "pin") {
		t.Fatalf("block = %q, want the declared read promised and the undeclared pin left out", pair)
	}
}
