package bridge

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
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
