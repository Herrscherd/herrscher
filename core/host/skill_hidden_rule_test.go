package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
	createHostLibrarySkill(t, skillLibraryRoot(statePath), "deploy")
	st := state.NewState(statePath)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	learned := t.TempDir()
	writeHostLearnedSkill(t, learned, "deploy")
	engine := skills.NewEngine([]string{learned})
	hidden, err := SkillsHiddenReader(statePath, t.TempDir(), "lead")()
	if err != nil {
		t.Fatal(err)
	}
	engine.SetHidden(hidden)
	if menu := engine.Menu("", noSkillNotices{}); !strings.Contains(menu, "deploy") {
		t.Fatalf("menu = %q, want the learned deploy: no set cites the library copy", menu)
	}
}

func TestLibraryCopyCitedByAnAgentHidesTheLearnedSkillOutsideIt(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	createHostLibrarySkill(t, skillLibraryRoot(statePath), "deploy")
	st := state.NewState(statePath)
	for _, sess := range []state.Session{
		{Person: authz.LocalPersonID, Name: "builder-lead", ChannelID: "c1", Agent: "builder"},
		{Person: authz.LocalPersonID, Name: "free", ChannelID: "c2"},
	} {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SetSkillAgentUse("builder", state.SkillActivation{Name: "deploy"}, true); err != nil {
		t.Fatal(err)
	}
	learned := t.TempDir()
	writeHostLearnedSkill(t, learned, "deploy")

	withAgent := skills.NewEngine([]string{learned})
	hidden, err := SkillsHiddenReader(statePath, t.TempDir(), "builder-lead")()
	if err != nil {
		t.Fatal(err)
	}
	withAgent.SetHidden(hidden)
	if menu := withAgent.Menu("", noSkillNotices{}); !strings.Contains(menu, "deploy") {
		t.Fatalf("agent menu = %q, want the library deploy active for its agent", menu)
	}

	withoutAgent := skills.NewEngine([]string{learned})
	hidden, err = SkillsHiddenReader(statePath, t.TempDir(), "free")()
	if err != nil {
		t.Fatal(err)
	}
	withoutAgent.SetHidden(hidden)
	if menu := withoutAgent.Menu("", noSkillNotices{}); strings.Contains(menu, "deploy") {
		t.Fatalf("session without agent menu = %q, want deploy hidden: the agent set cites it", menu)
	}
}
