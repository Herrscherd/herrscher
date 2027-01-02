package skillcmd

import (
	"encoding/json"
	"strings"
	"testing"
)

type projectionView struct {
	Provider string `json:"provider"`
	Name     string `json:"name"`
	Mode     string `json:"mode"`
}

func engineFixtures() []AgentEngine {
	return []AgentEngine{
		{Provider: "alpha", Name: "Alpha Engine", SkillsDir: ".alpha/skills"},
		{Provider: "relay", SkillsDir: ""},
	}
}

func TestProjectionsNamesEachEngineWithItsNativeOrRelayedMode(t *testing.T) {
	b := newBench(t)
	b.engines = engineFixtures()

	var rows []projectionView
	b.decode(t, &rows, local, "projections")
	if len(rows) != 2 {
		t.Fatalf("projections = %+v, want one row per engine", rows)
	}
	if rows[0] != (projectionView{Provider: "alpha", Name: "Alpha Engine", Mode: "native"}) {
		t.Fatalf("native engine row = %+v", rows[0])
	}
	if rows[1] != (projectionView{Provider: "relay", Mode: "relayed"}) {
		t.Fatalf("relayed engine row = %+v", rows[1])
	}
}

func TestProjectionsOmitsAnEmptyName(t *testing.T) {
	b := newBench(t)
	b.engines = []AgentEngine{{Provider: "relay"}}

	encoded := b.mustRunJSON(t, local, "projections")
	if strings.Contains(encoded, `"name"`) {
		t.Fatalf("projections = %s, want no name key for an engine without a display name", encoded)
	}
	if !strings.Contains(encoded, `"provider":"relay"`) || !strings.Contains(encoded, `"mode":"relayed"`) {
		t.Fatalf("projections = %s", encoded)
	}
}

func TestProjectionsIsAnEmptyArrayWithoutEngines(t *testing.T) {
	b := newBench(t)

	var decoded []json.RawMessage
	b.decode(t, &decoded, local, "projections")
	if decoded == nil || len(decoded) != 0 {
		t.Fatalf("projections = %v, want an empty array", decoded)
	}
}

func TestProjectionsTextIsOneLinePerEngine(t *testing.T) {
	b := newBench(t)
	b.engines = engineFixtures()

	text := b.mustRun(t, local, "projections")
	lines := strings.Split(text, "\n")
	if len(lines) != 2 {
		t.Fatalf("text = %q, want one line per engine", text)
	}
	for _, want := range []string{"Alpha Engine (alpha) · native, loads its skills from its folder", "relay (relay) · relayed, the host passes the menu and the body"} {
		if !strings.Contains(text, want) {
			t.Fatalf("text = %q, want the line %q", text, want)
		}
	}
}

func TestProjectionsTextSaysNoEngineWhenThereIsNone(t *testing.T) {
	b := newBench(t)

	if text := b.mustRun(t, local, "projections"); !strings.Contains(text, "no agent engine is compiled in") {
		t.Fatalf("text = %q, want the empty message", text)
	}
}
