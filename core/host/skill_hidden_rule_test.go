package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/skilltest"
	"github.com/Herrscherd/herrscher/core/skills"
)

type noSkillNotices struct{}

func (noSkillNotices) MenuMore(int, []string) string { return "" }

func (noSkillNotices) ExpansionCut(string, string) string { return "" }

func writeHostLearnedSkill(t *testing.T, root, name string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: " + name + "\ndescription: learned " + name + "\n---\nlearned step\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryCopyWithoutACitingSetLeavesTheLearnedSkillInTheMenu(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	skilltest.Create(t, skillview.LibraryRoot(statePath), "deploy")
	st := state.NewState(statePath)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	learned := t.TempDir()
	writeHostLearnedSkill(t, learned, "deploy")
	engine := skills.NewEngine([]string{learned})
	hidden, err := skillview.Hidden(statePath, t.TempDir(), "lead")()
	if err != nil {
		t.Fatal(err)
	}
	engine.SetHidden(hidden)
	if menu := engine.Menu("", noSkillNotices{}.MenuMore); !strings.Contains(menu, "deploy") {
		t.Fatalf("menu = %q, want the learned deploy: no set cites the library copy", menu)
	}
}

func TestLibraryCopyCitedByAnAgentHidesTheLearnedSkillOutsideIt(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	skilltest.Create(t, skillview.LibraryRoot(statePath), "deploy")
	st := state.NewState(statePath)
	for _, sess := range []state.Session{
		{Person: authz.LocalPersonID, Name: "builder-lead", ChannelID: "c1", Agent: "builder"},
		{Person: authz.LocalPersonID, Name: "free", ChannelID: "c2"},
	} {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SetSkillAgentUse("builder", skilllibrary.Activation{Name: "deploy"}, true); err != nil {
		t.Fatal(err)
	}
	learned := t.TempDir()
	writeHostLearnedSkill(t, learned, "deploy")

	withAgent := skills.NewEngine([]string{learned})
	hidden, err := skillview.Hidden(statePath, t.TempDir(), "builder-lead")()
	if err != nil {
		t.Fatal(err)
	}
	withAgent.SetHidden(hidden)
	if menu := withAgent.Menu("", noSkillNotices{}.MenuMore); !strings.Contains(menu, "deploy") {
		t.Fatalf("agent menu = %q, want the library deploy active for its agent", menu)
	}

	withoutAgent := skills.NewEngine([]string{learned})
	hidden, err = skillview.Hidden(statePath, t.TempDir(), "free")()
	if err != nil {
		t.Fatal(err)
	}
	withoutAgent.SetHidden(hidden)
	if menu := withoutAgent.Menu("", noSkillNotices{}.MenuMore); strings.Contains(menu, "deploy") {
		t.Fatalf("session without agent menu = %q, want deploy hidden: the agent set cites it", menu)
	}
}

func menuBesideTheLibrary(t *testing.T, st *state.State, installed string) string {
	t.Helper()
	engine := skills.NewEngine([]string{installed})
	hidden, err := skillview.Hidden(st.Path(), t.TempDir(), "free")()
	if err != nil {
		t.Fatal(err)
	}
	engine.SetHidden(hidden)
	return engine.Menu("", noSkillNotices{}.MenuMore)
}

func TestAMemberTakingAnInstalledNameDoesNotRemoveTheInstalledSkill(t *testing.T) {
	cases := map[string][]string{
		"create":  {"skill", "create", "deploy", "--body=" + skillTestBody("deploy", "mine")},
		"promote": {"skill", "promote", "agents/ana/skills/deploy"},
	}
	for verb, args := range cases {
		t.Run(verb, func(t *testing.T) {
			st := skillTestStore(t)
			h := skillTestHub(t, st)
			skillTestLearned(t)
			installed := t.TempDir()
			writeHostLearnedSkill(t, installed, "deploy")
			skillTestMustRun(t, h, skillTestAlice, args...)
			if menu := menuBesideTheLibrary(t, st, installed); !strings.Contains(menu, "learned deploy") {
				t.Fatalf("menu after a member's %s = %q, want the installed deploy still there", verb, menu)
			}
			if _, err := st.SetSkillAgentUse("builder", skilllibrary.Activation{Name: "deploy"}, true); err != nil {
				t.Fatal(err)
			}
			if menu := menuBesideTheLibrary(t, st, installed); strings.Contains(menu, "learned deploy") {
				t.Fatalf("menu = %q, want deploy hidden once a set cites the library name", menu)
			}
		})
	}
}
