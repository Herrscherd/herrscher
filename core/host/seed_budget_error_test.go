package host

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func writeSeedAgentBudget(t *testing.T, stateDir, content string) {
	t.Helper()
	agentDir := filepath.Join(stateDir, "agents", "alpha")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "skills-budget"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runSeedOneTurn(t *testing.T, sess state.Session, runtime oneShotSeedRuntime) []contracts.Event {
	t.Helper()
	in := make(chan contracts.Event, 2)
	in <- contracts.Event{T: eventwire.EventLanguage, Value: languageTag(i18n.French)}
	in <- contracts.Event{T: eventwire.EventInput, Text: "hello"}
	close(in)
	out := make(chan contracts.Event, 8)
	bridgeErr := make(chan error, 1)
	runOneShotBridge(context.Background(), func() {}, sess, nil, runtime, in, out, bridgeErr)
	if err := <-bridgeErr; err != nil {
		t.Fatalf("the seed must answer the turn rather than end with an error, got %v", err)
	}
	var events []contracts.Event
	for len(out) > 0 {
		events = append(events, <-out)
	}
	return events
}

func seedRefusals(events []contracts.Event) []string {
	var texts []string
	for i := range events {
		if events[i].Outcome == contracts.TurnFailed {
			texts = append(texts, events[i].Text)
		}
	}
	return texts
}

func TestTheSeedReportsAMalformedSkillBudgetInTheSessionLanguage(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv("HOME", t.TempDir())
	writeSeedAgentBudget(t, stateDir, `{"menuToken":300}`)
	french := func(string) languageSource {
		return func() i18n.Language { return i18n.French }
	}
	runtime := oneShotSeedRuntime{
		desk:            seedDesk(t),
		persists:        newPersistWrites(),
		messages:        clitext.NewMessages(),
		cliMessages:     clitext.NewMessages(),
		sessionLanguage: french,
		backend: func(context.Context, state.Session) (contracts.Backend, error) {
			return idleSeedBackend{}, nil
		},
	}
	refusals := seedRefusals(runSeedOneTurn(t, state.Session{Person: state.LocalPersonID, Name: "solo", Agent: "alpha", ChannelID: "channel"}, runtime))
	if len(refusals) != 1 || !strings.Contains(refusals[0], "Le budget des compétences de l'agent alpha est illisible") {
		t.Fatalf("the turn must be refused in the session language naming the agent, got %q", refusals)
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
	writeSeedAgentBudget(t, stateDir, `{"menuTokens":1}`)
	workspace := t.TempDir()
	skillDir := filepath.Join(workspace, filepath.FromSlash(backendfixture.SkillsDir), "demo")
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
		messages:        clitext.NewMessages(),
		cliMessages:     clitext.NewMessages(),
		sessionLanguage: french,
		backend: func(context.Context, state.Session) (contracts.Backend, error) {
			return idleSeedBackend{}, nil
		},
	}
	sess := state.Session{Person: state.LocalPersonID, Name: "solo", Agent: "alpha", ChannelID: "channel", Dir: workspace}
	refusals := seedRefusals(runSeedOneTurn(t, sess, runtime))
	if len(refusals) != 1 || !strings.Contains(refusals[0], "Le budget du menu des compétences (1 jetons) est inférieur aux") {
		t.Fatalf("the turn must be refused in the session language with the floor, got %q", refusals)
	}
}
