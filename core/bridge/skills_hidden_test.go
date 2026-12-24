package bridge

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

func hiddenFixture(t *testing.T) (string, string, string) {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	libraryDir := filepath.Join(filepath.Dir(statePath), "skill-library")
	return statePath, libraryDir, t.TempDir()
}

func createLibrarySkill(t *testing.T, libraryDir, name string) {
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

func TestLibraryHiddenReaderHidesWhatTheAgentSetDoesNotActivate(t *testing.T) {
	statePath, libraryDir, sessionDir := hiddenFixture(t)
	createLibrarySkill(t, libraryDir, "pdf-fill")
	createLibrarySkill(t, libraryDir, "web")
	live := state.NewState(statePath)
	if err := live.SetSkillAgentUse("builder", state.SkillActivation{Name: "web"}, true); err != nil {
		t.Fatal(err)
	}

	hidden, err := LibraryHiddenReader(statePath, libraryDir, sessionDir, "builder", "")()
	if err != nil {
		t.Fatal(err)
	}
	if !hidden["pdf-fill"] || hidden["web"] {
		t.Fatalf("hidden = %v, want pdf-fill hidden and web shown", hidden)
	}
}

func TestLibraryHiddenReaderTakesAChangeOnTheNextTurn(t *testing.T) {
	statePath, libraryDir, sessionDir := hiddenFixture(t)
	createLibrarySkill(t, libraryDir, "pdf-fill")
	live := state.NewState(statePath)
	reader := LibraryHiddenReader(statePath, libraryDir, sessionDir, "", "")
	hidden, err := reader()
	if err != nil {
		t.Fatal(err)
	}
	if !hidden["pdf-fill"] {
		t.Fatalf("hidden = %v, want pdf-fill hidden before any activation", hidden)
	}

	if err = live.SetSkillDefaultUse(state.SkillActivation{Name: "pdf-fill"}, true); err != nil {
		t.Fatal(err)
	}

	hidden, err = reader()
	if err != nil {
		t.Fatal(err)
	}
	if hidden["pdf-fill"] {
		t.Fatalf("hidden = %v, want pdf-fill shown from the next read", hidden)
	}
}

func TestLibraryHiddenReaderHidesAnInactiveSkillOfASessionWithoutAgent(t *testing.T) {
	statePath, libraryDir, sessionDir := hiddenFixture(t)
	createLibrarySkill(t, libraryDir, "pdf-fill")
	live := state.NewState(statePath)
	if err := live.SetSkillAgentUse("builder", state.SkillActivation{Name: "pdf-fill"}, true); err != nil {
		t.Fatal(err)
	}
	hidden, err := LibraryHiddenReader(statePath, libraryDir, sessionDir, "", "")()
	if err != nil {
		t.Fatal(err)
	}
	if !hidden["pdf-fill"] {
		t.Fatalf("hidden = %v, want pdf-fill hidden for a session without agent", hidden)
	}
}

func TestLibraryHiddenReaderReturnsNoSetWhenTheStateIsUnreadable(t *testing.T) {
	statePath, libraryDir, sessionDir := hiddenFixture(t)
	if err := os.WriteFile(statePath, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	hidden, err := LibraryHiddenReader(statePath, libraryDir, sessionDir, "", "")()
	if err == nil || hidden != nil {
		t.Fatalf("hidden = %v, err = %v; want no set and an error", hidden, err)
	}
}

func TestSkillSessionHidesTheSkillsItIsGiven(t *testing.T) {
	repo := t.TempDir()
	writeBridgeSkill(t, repo, "pdf-fill", "FILL")
	writeBridgeSkill(t, repo, "web", "BROWSE")
	session := newHiddenSkillSession(testLogger(), nil, repo, nil, func() (map[string]bool, error) {
		return map[string]bool{"pdf-fill": true}, nil
	})
	session.engine = skills.NewEngine([]string{repo})

	session.applyHidden()

	menu := session.engine.Menu("", newSkillNotices(i18n.English, newBridgeMessages(testLogger())))
	if containsText(menu, "pdf-fill") || !containsText(menu, "web") {
		t.Fatalf("menu = %s, want pdf-fill hidden and web shown", menu)
	}
}

func TestSkillSessionKeepsTheSetInForceWhenTheStateCannotBeRead(t *testing.T) {
	repo := t.TempDir()
	writeBridgeSkill(t, repo, "pdf-fill", "FILL")
	reads := 0
	session := newHiddenSkillSession(testLogger(), nil, repo, nil, func() (map[string]bool, error) {
		reads++
		if reads == 1 {
			return map[string]bool{"pdf-fill": true}, nil
		}
		return nil, errors.New("state unreadable")
	})
	session.engine = skills.NewEngine([]string{repo})
	session.applyHidden()

	session.applyHidden()

	if containsText(session.engine.Menu("", newSkillNotices(i18n.English, newBridgeMessages(testLogger()))), "pdf-fill") {
		t.Fatal("an unreadable state must keep the previous hidden set, not show the skill again")
	}
}

func TestSkillSessionAppliesTheSetEvenWhenALibraryRecordIsCorrupt(t *testing.T) {
	repo := t.TempDir()
	writeBridgeSkill(t, repo, "web", "BROWSE")
	session := newHiddenSkillSession(testLogger(), nil, repo, nil, func() (map[string]bool, error) {
		return map[string]bool{"web": true}, errors.New("record unreadable")
	})
	session.engine = skills.NewEngine([]string{repo})

	session.applyHidden()

	if containsText(session.engine.Menu("", newSkillNotices(i18n.English, newBridgeMessages(testLogger()))), "web") {
		t.Fatal("a corrupt record is hidden and reported, the other skills keep working")
	}
}

func writeBridgeSkill(t *testing.T, root, name, body string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: " + name + "\ndescription: " + name + " skill\n---\n" + body
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
}

func containsText(text, part string) bool {
	return strings.Contains(text, part)
}

func TestHubSkillSessionHidesTheSkillsItsOptionsGive(t *testing.T) {
	repo := t.TempDir()
	writeBridgeSkill(t, repo, "pdf-fill", "FILL")
	writeBridgeSkill(t, repo, "web", "BROWSE")
	opts := Options{Log: testLogger(), SkillsHidden: func() (map[string]bool, error) {
		return map[string]bool{"pdf-fill": true}, nil
	}}
	session := hubSkillSession(opts, nil, repo)
	session.engine = skills.NewEngine([]string{repo})

	session.applyHidden()

	menu := session.engine.Menu("", newSkillNotices(i18n.English, newBridgeMessages(testLogger())))
	if containsText(menu, "pdf-fill") || !containsText(menu, "web") {
		t.Fatalf("menu = %s, want pdf-fill hidden and web shown", menu)
	}
}
