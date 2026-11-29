package host

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTheSeedReportsAMalformedSkillBudgetInTheSessionLanguage(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv("HOME", t.TempDir())
	agentDir := filepath.Join(stateDir, "agents", "alpha")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "skills-budget"), []byte(`{"menuToken":300}`), 0o600); err != nil {
		t.Fatal(err)
	}
	french := func(string) languageSource {
		return func() i18n.Language { return i18n.French }
	}
	runtime := oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: newHostMessages(), cliMessages: clitext.NewMessages(), sessionLanguage: french}
	bridgeErr := make(chan error, 1)
	runOneShotBridge(context.Background(), func() {}, state.Session{Name: "solo", Agent: "alpha", ChannelID: "channel"}, nil, runtime, make(chan contracts.Event), make(chan contracts.Event, 1), bridgeErr)
	err := <-bridgeErr
	if err == nil {
		t.Fatal("a malformed skills budget must end the seed with an error")
	}
	if !strings.Contains(err.Error(), "Le budget des compétences de l'agent alpha est illisible") {
		t.Fatalf("seed error must be in the session language, got %q", err.Error())
	}
}

type idleSeedBackend struct{}

func (idleSeedBackend) Respond(context.Context, contracts.Prompt, func(contracts.BackendEvent)) (string, error) {
	return "", nil
}

func (idleSeedBackend) Close() error { return nil }

func TestTheSeedReportsAMenuFloorInTheSessionLanguage(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv("HOME", t.TempDir())
	agentDir := filepath.Join(stateDir, "agents", "alpha")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "skills-budget"), []byte(`{"menuTokens":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	skillDir := filepath.Join(workspace, ".claude", "skills", "demo")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: demo\ndescription: a demo\n---\nDEMO BODY\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	french := func(string) languageSource {
		return func() i18n.Language { return i18n.French }
	}
	runtime := oneShotSeedRuntime{
		desk:            seedDesk(t),
		persists:        newPersistWrites(),
		messages:        newHostMessages(),
		cliMessages:     clitext.NewMessages(),
		sessionLanguage: french,
		backend: func(context.Context, state.Session) (contracts.Backend, error) {
			return idleSeedBackend{}, nil
		},
	}
	bridgeErr := make(chan error, 1)
	sess := state.Session{Name: "solo", Agent: "alpha", ChannelID: "channel", Dir: workspace}
	runOneShotBridge(context.Background(), func() {}, sess, nil, runtime, make(chan contracts.Event), make(chan contracts.Event, 1), bridgeErr)
	err := <-bridgeErr
	if err == nil {
		t.Fatal("a menu budget below its floor must end the seed with an error")
	}
	if !strings.Contains(err.Error(), "Le budget du menu des compétences (1 jetons) est inférieur aux") {
		t.Fatalf("seed error must be in the session language, got %q", err.Error())
	}
}
