package host

import (
	"context"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type plainSeedBackend struct{}

func (plainSeedBackend) Respond(context.Context, contracts.Prompt, func(backend.Event)) (string, error) {
	return "Bonjour, c'est noté.", nil
}

func (plainSeedBackend) Close() error { return nil }

func TestDaemonSeedPersistsTheUserAndAssistantTurn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	sessionTab := idleTable()
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	partDir := t.TempDir()
	isolateSeedAgent(t, partDir, "orchestrator")
	statePath := filepath.Join(partDir, "state.json")
	st := state.NewState(statePath)
	if err := st.AddSessionInSlot(state.Session{
		Name: "orchestrator", ChannelID: "channel", Agent: "orchestrator",
	}, nil); err != nil {
		t.Fatal(err)
	}
	sup := idleSupervisor(ctx, t)
	h := servedTestHub(ctx, t, Options{Runtime: testRuntime(t), StatePath: statePath}, hubNeeds{store: st, bridges: sup, partDir: partDir, approvals: approvalTab, sessions: sessionTab, writes: config.PluginWritesAllow, runtime: isolatedRuntimeDir(t), asked: consentOver(st, approvalTab)})
	h.seeds.backend = func(context.Context, state.Session) (backend.Backend, error) {
		return plainSeedBackend{}, nil
	}

	const task = "Résume la note en une phrase."
	reply, err := dispatchText(WithLocalOperator(ctx), h, []string{
		"session", "seed",
		"--name", "orchestrator",
		"--task", task,
		"--turn-id", "turn-transcript",
	})
	if err != nil {
		t.Fatal(err)
	}
	if reply != "Bonjour, c'est noté." {
		t.Fatalf("seed reply = %q", reply)
	}

	transcript := transcripts.Read(discardLogger(), transcripts.Path(partDir, "orchestrator"), 0)
	if len(transcript) != 2 ||
		transcript[0].Role != "user" ||
		transcript[0].Text != task ||
		transcript[1].Role != "assistant" ||
		transcript[1].Text != reply {
		t.Fatalf("daemon seed transcript = %+v, want exact user/assistant turn", transcript)
	}
}
