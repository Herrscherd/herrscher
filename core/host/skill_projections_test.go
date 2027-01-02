package host

import (
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary/skillcmd"
)

func TestEngineListKeepsOnlyEnginesThatDeclareThemselves(t *testing.T) {
	plugins := []plugin.Plugin{
		{Manifest: contracts.Manifest{Kind: "agent", DisplayName: "Agent"}, Declaration: &backend.Declaration{SkillsDir: ".agent/skills"}},
		{Manifest: contracts.Manifest{Kind: "relay", DisplayName: "Relay"}, Declaration: &backend.Declaration{}},
		{Manifest: contracts.Manifest{Kind: "imagegen", DisplayName: "Images"}},
	}

	got := engineList(plugins)
	want := []skillcmd.AgentEngine{
		{Provider: "agent", Name: "Agent", SkillsDir: ".agent/skills"},
		{Provider: "relay", Name: "Relay"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("engineList = %+v, want %+v", got, want)
	}
}

func TestSkillProjectionsRunsThroughTheHostTree(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)

	encoded := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "projections", "--json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(encoded), &rows); err != nil {
		t.Fatalf("projections = %q, want a JSON array: %v", encoded, err)
	}
	for _, row := range rows {
		if row["mode"] != "native" && row["mode"] != "relayed" {
			t.Fatalf("row = %v, want a native or relayed mode", row)
		}
	}
}
