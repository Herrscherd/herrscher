package host

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
	if _, _, err := skilllibrary.Open(libraryDir, nil).Create(t.Context(), spec, by, content, "", nil); err != nil {
		t.Fatal(err)
	}
}

func readHidden(t *testing.T, read func() (map[string]bool, error)) map[string]bool {
	t.Helper()
	hidden, err := read()
	if err != nil {
		t.Fatal(err)
	}
	return hidden
}

func TestSkillsHiddenReaderFollowsTheAgentAndParentOfTheSessionEachTurn(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	libraryDir := skillLibraryRoot(statePath)
	createHostLibrarySkill(t, libraryDir, "pdf-fill")
	createHostLibrarySkill(t, libraryDir, "web")
	st := state.NewState(statePath)
	for _, sess := range []state.Session{
		{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1", Agent: "builder"},
		{Person: authz.LocalPersonID, Name: "child", ChannelID: "c2", Parent: "lead"},
		{Person: authz.LocalPersonID, Name: "free", ChannelID: "c3"},
	} {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SetSkillAgentUse("builder", skilllibrary.Activation{Name: "web"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetSkillAgentUse("other", skilllibrary.Activation{Name: "pdf-fill"}, true); err != nil {
		t.Fatal(err)
	}
	sessionDir := t.TempDir()

	lead := SkillsHiddenReader(statePath, sessionDir, "lead")
	child := SkillsHiddenReader(statePath, sessionDir, "child")
	free := SkillsHiddenReader(statePath, sessionDir, "free")

	hidden := readHidden(t, lead)
	if !hidden["pdf-fill"] || hidden["web"] {
		t.Fatalf("agent session hidden = %v, want pdf-fill hidden and web shown", hidden)
	}
	hidden = readHidden(t, child)
	if hidden["web"] {
		t.Fatalf("child hidden = %v, want web shown through the parent set", hidden)
	}
	hidden = readHidden(t, free)
	if !hidden["web"] || !hidden["pdf-fill"] {
		t.Fatalf("session without agent hidden = %v, want both hidden with no default set", hidden)
	}

	if _, err := st.SetSkillAgentUse("builder", skilllibrary.Activation{Name: "web"}, false); err != nil {
		t.Fatal(err)
	}
	hidden = readHidden(t, lead)
	if hidden["web"] {
		t.Fatalf("after removal hidden = %v, want web back in the local copies: no set cites it", hidden)
	}
}

func TestSkillsHiddenReaderKeepsTheSkillsHiddenWhenTheLibraryBecomesUnreadable(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	libraryDir := skillLibraryRoot(statePath)
	createHostLibrarySkill(t, libraryDir, "pdf-fill")
	st := state.NewState(statePath)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetSkillAgentUse("other", skilllibrary.Activation{Name: "pdf-fill"}, true); err != nil {
		t.Fatal(err)
	}
	reader := SkillsHiddenReader(statePath, t.TempDir(), "lead")
	hidden, err := reader()
	if err != nil || !hidden["pdf-fill"] {
		t.Fatalf("first turn hidden = %v, err = %v; want pdf-fill hidden", hidden, err)
	}

	if err = os.RemoveAll(libraryDir); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(libraryDir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	hidden, err = reader()
	if err == nil || hidden != nil {
		t.Fatalf("unreadable library hidden = %v, err = %v; want no set and an error", hidden, err)
	}
}

func TestSkillsHiddenReaderHidesARecordItCannotReadAndKeepsTheOthers(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	libraryDir := skillLibraryRoot(statePath)
	createHostLibrarySkill(t, libraryDir, "pdf-fill")
	createHostLibrarySkill(t, libraryDir, "web")
	recordPath := filepath.Join(libraryDir, "web", "skill.json")
	if err := os.Remove(recordPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(recordPath, 0o700); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(statePath)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSkillDefaultUse(skilllibrary.Activation{Name: "web"}, true); err != nil {
		t.Fatal(err)
	}
	hidden, err := SkillsHiddenReader(statePath, t.TempDir(), "lead")()
	if err == nil || !hidden["web"] || hidden["pdf-fill"] {
		t.Fatalf("hidden = %v, err = %v; want the cited unreadable web hidden with its error, and the uncited pdf-fill kept", hidden, err)
	}
}

func TestSkillsHiddenReaderMasksNothingWhenNoSetCitesTheUnreadableRecord(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	libraryDir := skillLibraryRoot(statePath)
	createHostLibrarySkill(t, libraryDir, "web")
	recordPath := filepath.Join(libraryDir, "web", "skill.json")
	if err := os.Remove(recordPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(recordPath, 0o700); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(statePath)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	hidden, err := SkillsHiddenReader(statePath, t.TempDir(), "lead")()
	if err == nil || len(hidden) != 0 {
		t.Fatalf("hidden = %v, err = %v; want the error and nothing hidden", hidden, err)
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
