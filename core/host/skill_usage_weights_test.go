package host

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/skills"
)

func activatedNames(activations []skilllibrary.Activation) []string {
	names := make([]string, 0, len(activations))
	for _, activation := range activations {
		names = append(names, activation.Name)
	}
	slices.Sort(names)
	return names
}

func menuTokensOf(names []string) int {
	total := 0
	for _, name := range names {
		total += skills.MenuTokens(name, name+" skill")
	}
	return total
}

func TestUsageWeightsAreTheMenusTheStateGivesASession(t *testing.T) {
	dir := t.TempDir()
	st, _ := providedTestState(t, dir)
	if err := st.SetSkillDefaultUse(skilllibrary.Activation{Name: "web"}, true); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "sub", Parent: "lead", ChannelID: "c2", Dir: dir}, nil); err != nil {
		t.Fatal(err)
	}
	builder := activatedNames(st.SkillActivationsFor("builder", ""))
	if !slices.Equal(builder, []string{"cond", "web"}) {
		t.Fatalf("builder's set = %v, want cond and web", builder)
	}
	if inherited := activatedNames(st.SkillActivationsFor("", "lead")); !slices.Equal(inherited, builder) {
		t.Fatalf("a sub-session of lead gets %v, want the builder set %v", inherited, builder)
	}
	defaults := activatedNames(st.SkillActivationsFor("", ""))
	if !slices.Equal(defaults, []string{"web"}) {
		t.Fatalf("no-agent set = %v, want web", defaults)
	}
	h := skillTestHub(t, st)
	encoded := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "usage", "--json")
	var report struct {
		Weights []struct {
			Agent      string `json:"agent"`
			Menu       int    `json:"menuTokens"`
			Incomplete bool   `json:"incomplete"`
		} `json:"weights"`
	}
	if err := json.Unmarshal([]byte(encoded), &report); err != nil {
		t.Fatalf("%s does not decode: %v", encoded, err)
	}
	for _, weight := range report.Weights {
		if weight.Incomplete {
			t.Fatalf("weight %+v is incomplete, want every activated skill counted", weight)
		}
		switch weight.Agent {
		case "builder":
			if weight.Menu != menuTokensOf(builder) {
				t.Fatalf("builder weight = %d, want the menu of its session's set %d", weight.Menu, menuTokensOf(builder))
			}
		case "":
			if weight.Menu != menuTokensOf(defaults) {
				t.Fatalf("no-agent weight = %d, want the menu of the default set %d", weight.Menu, menuTokensOf(defaults))
			}
		}
	}
}
