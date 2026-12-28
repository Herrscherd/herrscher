package host

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/skilltest"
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

type menuWeight struct {
	Agent      string `json:"agent"`
	Menu       int    `json:"menuTokens"`
	Incomplete bool   `json:"incomplete"`
}

func usageWeights(t *testing.T, st *state.State) []menuWeight {
	t.Helper()
	encoded := skillTestMustRun(t, skillTestHub(t, st), authz.LocalPrincipal, "skill", "usage", "--json")
	var report struct {
		Weights []menuWeight `json:"weights"`
	}
	if err := json.Unmarshal([]byte(encoded), &report); err != nil {
		t.Fatalf("%s does not decode: %v", encoded, err)
	}
	return report.Weights
}

func TestUsageWeightsAreTheMenusTheStateGivesASession(t *testing.T) {
	dir := t.TempDir()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1", Agent: "builder", Dir: dir}, nil); err != nil {
		t.Fatal(err)
	}
	for _, activation := range []skilllibrary.Activation{{Name: "web"}, {Name: "cond", Condition: "locked/ready.txt"}} {
		if _, err := st.SetSkillAgentUse("builder", activation, true); err != nil {
			t.Fatal(err)
		}
		skilltest.Create(t, skillview.LibraryRoot(st.Path()), activation.Name)
	}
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
	want := []menuWeight{{Menu: menuTokensOf(defaults)}, {Agent: "builder", Menu: menuTokensOf(builder)}}
	if got := usageWeights(t, st); !slices.Equal(got, want) {
		t.Fatalf("weights = %+v, want the menus of the two sets, each complete: %+v", got, want)
	}
}
