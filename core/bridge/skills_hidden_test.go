package bridge

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/skills"
)

func TestSkillSessionHidesTheSkillsItIsGiven(t *testing.T) {
	repo := t.TempDir()
	writeBridgeSkill(t, repo, "pdf-fill", "FILL")
	writeBridgeSkill(t, repo, "web", "BROWSE")
	session := newSkillSession(testLogger(), nil, repo, Budgets{}, Skills{Hidden: func() (map[string]bool, error) {
		return map[string]bool{"pdf-fill": true}, nil
	}})
	session.engine = skills.NewEngine([]string{repo})

	session.applyHidden()

	menu := session.engine.Menu("", newSkillNotices(i18n.English, newBridgeMessages(testLogger())).MenuMore)
	if containsText(menu, "pdf-fill") || !containsText(menu, "web") {
		t.Fatalf("menu = %s, want pdf-fill hidden and web shown", menu)
	}
}

func TestSkillSessionKeepsTheSetInForceWhenTheStateCannotBeRead(t *testing.T) {
	repo := t.TempDir()
	writeBridgeSkill(t, repo, "pdf-fill", "FILL")
	reads := 0
	session := newSkillSession(testLogger(), nil, repo, Budgets{}, Skills{Hidden: func() (map[string]bool, error) {
		reads++
		if reads == 1 {
			return map[string]bool{"pdf-fill": true}, nil
		}
		return nil, errors.New("state unreadable")
	}})
	session.engine = skills.NewEngine([]string{repo})
	session.applyHidden()

	session.applyHidden()

	if containsText(session.engine.Menu("", newSkillNotices(i18n.English, newBridgeMessages(testLogger())).MenuMore), "pdf-fill") {
		t.Fatal("an unreadable state must keep the previous hidden set, not show the skill again")
	}
}

func TestSkillSessionAppliesTheSetEvenWhenALibraryRecordIsCorrupt(t *testing.T) {
	repo := t.TempDir()
	writeBridgeSkill(t, repo, "web", "BROWSE")
	session := newSkillSession(testLogger(), nil, repo, Budgets{}, Skills{Hidden: func() (map[string]bool, error) {
		return map[string]bool{"web": true}, errors.New("record unreadable")
	}})
	session.engine = skills.NewEngine([]string{repo})

	session.applyHidden()

	if containsText(session.engine.Menu("", newSkillNotices(i18n.English, newBridgeMessages(testLogger())).MenuMore), "web") {
		t.Fatal("a corrupt record is hidden and reported, the other skills keep working")
	}
}

func TestSkillSessionLogsPreviousSkillsKeptOnlyWhenASetWasInForce(t *testing.T) {
	repo := t.TempDir()
	writeBridgeSkill(t, repo, "web", "BROWSE")
	var logs bytes.Buffer
	reads := 0
	session := newSkillSession(obs.NewLogger(&logs, slog.LevelDebug), nil, repo, Budgets{}, Skills{Hidden: func() (map[string]bool, error) {
		reads++
		if reads == 2 {
			return map[string]bool{"web": true}, nil
		}
		return nil, errors.New("state unreadable")
	}})
	session.engine = skills.NewEngine([]string{repo})

	session.applyHidden()
	if strings.Contains(logs.String(), "previous skills kept") || !strings.Contains(logs.String(), "no activation in force") {
		t.Fatalf("first unreadable read logged %q, want no activation in force and no previous skills kept", logs.String())
	}
	session.applyHidden()
	logs.Reset()
	session.applyHidden()
	if !strings.Contains(logs.String(), "previous skills kept") {
		t.Fatalf("unreadable read after a set was applied logged %q, want previous skills kept", logs.String())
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
	opts := Options{Log: testLogger(), Skills: Skills{Hidden: func() (map[string]bool, error) {
		return map[string]bool{"pdf-fill": true}, nil
	}}}
	session := newSkillSession(opts.Log, nil, repo, opts.Budgets, opts.Skills)
	session.engine = skills.NewEngine([]string{repo})

	session.applyHidden()

	menu := session.engine.Menu("", newSkillNotices(i18n.English, newBridgeMessages(testLogger())).MenuMore)
	if containsText(menu, "pdf-fill") || !containsText(menu, "web") {
		t.Fatalf("menu = %s, want pdf-fill hidden and web shown", menu)
	}
}
