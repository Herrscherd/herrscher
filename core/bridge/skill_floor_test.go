package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	frenchFloorRefusal  = "Le budget du menu des compétences (1 jetons) est inférieur aux"
	englishFloorRefusal = "The skills menu budget (1 tokens) is below the"
)

func writeLanguageConfig(t *testing.T, stateDir, language string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(stateDir, "config.json"), []byte(`{"language":"`+language+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMenuFloorRefusalIsLocalizedOnTheSessionPath(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: englishFloorRefusal},
		{lang: i18n.French, want: frenchFloorRefusal},
	}
	for _, tc := range cases {
		t.Run(tc.lang.String(), func(t *testing.T) {
			t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
			t.Setenv("HOME", t.TempDir())
			workspace := t.TempDir()
			writeBridgeSkill(t, workspace)
			newBackend := func(string) (contracts.Backend, error) { return plainBackend{}, nil }
			err := RunUntilClosedIn(context.Background(), workspace, skills.Budget{Menu: 1}, tc.lang, newBackend, nil, "channel", make(chan contracts.Event), make(chan contracts.Event, 1))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("session refusal must be rendered in %s, got %v", tc.lang, err)
			}
		})
	}
}

func TestMenuFloorRefusalIsLocalizedOnTheHubPath(t *testing.T) {
	cases := []struct {
		language string
		want     string
	}{
		{language: "en", want: englishFloorRefusal},
		{language: "fr", want: frenchFloorRefusal},
	}
	for _, tc := range cases {
		t.Run(tc.language, func(t *testing.T) {
			stateDir := t.TempDir()
			t.Setenv("HERRSCHER_STATE_DIR", stateDir)
			t.Setenv("HOME", t.TempDir())
			writeLanguageConfig(t, stateDir, tc.language)
			workspace := t.TempDir()
			writeBridgeSkill(t, workspace)
			t.Chdir(workspace)
			newBackend := func(string) (contracts.Backend, error) { return plainBackend{}, nil }
			opts := Options{HubSocket: filepath.Join(workspace, "hub.sock"), ApprovalWait: time.Second, SkillsBudget: skills.Budget{Menu: 1}}
			err := Run(context.Background(), newBackend, nil, opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("hub refusal must be rendered in %s, got %v", tc.language, err)
			}
		})
	}
}

func writeSkillRootsConfig(t *testing.T, stateDir, root string) {
	t.Helper()
	buf, err := json.Marshal(map[string]any{"skills": map[string]any{"roots": []string{root}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "config.json"), buf, 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeGrownSkill(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "grown-skill")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: grown-skill\ndescription: a skill that only the grown root provides\n---\nBODY\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func menuFloorFor(eng *skills.Engine, messages *bridgeMessages) int {
	return max(
		eng.MenuFloor(newSkillNotices(i18n.English, messages)),
		eng.MenuFloor(newSkillNotices(i18n.French, messages)),
	)
}

func TestRouteInputRefusesAMenuFloorThatGrewMidSession(t *testing.T) {
	cases := []struct {
		lang   i18n.Language
		format string
	}{
		{lang: i18n.English, format: "The skills menu budget (%d tokens) is below the %d tokens"},
		{lang: i18n.French, format: "Le budget du menu des compétences (%d jetons) est inférieur aux %d jetons"},
	}
	for _, tc := range cases {
		t.Run(tc.lang.String(), func(t *testing.T) {
			stateDir := t.TempDir()
			t.Setenv("HERRSCHER_STATE_DIR", stateDir)
			t.Setenv("HOME", t.TempDir())
			workspace := t.TempDir()
			writeBridgeSkill(t, workspace)
			messages := newBridgeMessages()
			startFloor := menuFloorFor(skills.NewEngine(skills.Roots(workspace, nil)), messages)
			setup := skillSetup{dir: workspace, budget: skills.Budget{Menu: startFloor}, messages: messages}
			out := make(chan contracts.Event, 64)
			turn := contracts.Event{T: eventwire.EventInput, Text: "first turn"}
			if err := routeInput(context.Background(), setup, plainBackend{}, nil, out, turn, tc.lang); err != nil {
				t.Fatalf("the session must start while its budget covers the floor, got %v", err)
			}
			grownRoot := filepath.Join(t.TempDir(), strings.Repeat("long-skills-root-", 12))
			writeGrownSkill(t, grownRoot)
			writeSkillRootsConfig(t, stateDir, grownRoot)
			grownFloor := menuFloorFor(skills.NewEngine(skills.Roots(workspace, []string{grownRoot})), messages)
			if grownFloor <= startFloor {
				t.Fatalf("the grown root must raise the floor above %d, got %d", startFloor, grownFloor)
			}
			err := routeInput(context.Background(), setup, plainBackend{}, nil, out, turn, tc.lang)
			want := fmt.Sprintf(tc.format, startFloor, grownFloor)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("refusal must be rendered in %s as %q, got %v", tc.lang, want, err)
			}
		})
	}
}
