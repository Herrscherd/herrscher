package health_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/health"
)

func TestSelfToolsTokensAgentsAndDefaultUseSurviveTheWire(t *testing.T) {
	facts := health.SelfTools{Enabled: true, Exposure: "core", Tools: 3, SchemaBytes: 400, Tokens: 100, Agents: []string{"alpha", "beta"}, DefaultUse: true}
	raw, err := health.Encode(selfToolsSnapshot(facts))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := health.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	got := decoded.Checks[0].Facts.SelfTools
	if got == nil || got.Tokens != 100 || !slices.Equal(got.Agents, facts.Agents) || !got.DefaultUse {
		t.Fatalf("decoded self tools = %+v, from %s", got, raw)
	}
}

func TestSelfToolsWithoutAMeasureOrAnAgentWritesNeitherTokensNorAgents(t *testing.T) {
	raw, err := health.Encode(selfToolsSnapshot(health.SelfTools{Enabled: false, Exposure: "core"}))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, `"tokens"`) || strings.Contains(text, `"agents"`) || !strings.Contains(text, `"default_use":false`) {
		t.Fatalf("self tools = %s, want no tokens nor agents and default_use false", raw)
	}
}
