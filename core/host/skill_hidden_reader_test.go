package host

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

func createHostLibrarySkill(t *testing.T, libraryDir, name string) {
	t.Helper()
	by, err := skilllibrary.NewAuthor("local")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerPerson, "local")
	if err != nil {
		t.Fatal(err)
	}
	content := fstest.MapFS{"SKILL.md": {Data: []byte("---\nname: " + name + "\ndescription: " + name + " skill\n---\nbody\n")}}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceCreated}
	if _, err := skilllibrary.Open(libraryDir, nil).Create(t.Context(), spec, by, content, ""); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsHiddenReaderFollowsTheAgentAndParentOfTheSessionEachTurn(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	libraryDir := skillLibraryRoot(statePath)
	createHostLibrarySkill(t, libraryDir, "pdf-fill")
	createHostLibrarySkill(t, libraryDir, "web")
	st := state.NewState(statePath)
	for _, sess := range []state.Session{
		{Person: state.LocalPersonID, Name: "lead", ChannelID: "c1", Agent: "builder"},
		{Person: state.LocalPersonID, Name: "child", ChannelID: "c2", Parent: "lead"},
		{Person: state.LocalPersonID, Name: "free", ChannelID: "c3"},
	} {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetSkillAgentUse("builder", state.SkillActivation{Name: "web"}, true); err != nil {
		t.Fatal(err)
	}
	sessionDir := t.TempDir()

	lead := SkillsHiddenReader(statePath, sessionDir, "lead")
	child := SkillsHiddenReader(statePath, sessionDir, "child")
	free := SkillsHiddenReader(statePath, sessionDir, "free")

	hidden, err := lead()
	if err != nil {
		t.Fatal(err)
	}
	if !hidden["pdf-fill"] || hidden["web"] {
		t.Fatalf("agent session hidden = %v, want pdf-fill hidden and web shown", hidden)
	}
	hidden, err = child()
	if err != nil {
		t.Fatal(err)
	}
	if hidden["web"] {
		t.Fatalf("child hidden = %v, want web shown through the parent set", hidden)
	}
	hidden, err = free()
	if err != nil {
		t.Fatal(err)
	}
	if !hidden["web"] || !hidden["pdf-fill"] {
		t.Fatalf("session without agent hidden = %v, want both hidden with no default set", hidden)
	}

	if err = st.SetSkillAgentUse("builder", state.SkillActivation{Name: "web"}, false); err != nil {
		t.Fatal(err)
	}
	hidden, err = lead()
	if err != nil {
		t.Fatal(err)
	}
	if !hidden["web"] {
		t.Fatalf("after removal hidden = %v, want web hidden on the next turn", hidden)
	}
}

func TestSkillsHiddenReaderReturnsNoSetWhenTheStateIsUnreadable(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(statePath, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	hidden, err := SkillsHiddenReader(statePath, t.TempDir(), "lead")()
	if err == nil || hidden != nil {
		t.Fatalf("hidden = %v, err = %v; want no set and an error", hidden, err)
	}
}
