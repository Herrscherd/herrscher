package host

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type plainSeedBackend struct{}

func (plainSeedBackend) Respond(context.Context, contracts.Prompt, func(contracts.BackendEvent)) (string, error) {
	return "Bonjour, c'est noté.", nil
}

func (plainSeedBackend) Close() error { return nil }

func TestDaemonSeedPersistsTheUserAndAssistantTurn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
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
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: statePath}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	h := newHub(st, sup, nil, partDir, reg, nil, approvalTab, sessionTab, noConnectorVerbs)
	h.runtime = isolatedRuntimeDir(t)
	h.coordinator = &recordingCoord{}
	h.desk = hubDesk(st, approvalTab, sessionTab)
	h.eventPublisher = func(string, contracts.Event) {}
	h.seedBackend = func(context.Context, state.Session) (contracts.Backend, error) {
		return plainSeedBackend{}, nil
	}

	const task = "Résume la note en une phrase."
	reply, err := cli.Plain(h.Dispatch(WithLocalOperator(ctx), []string{
		"session", "seed",
		"--name", "orchestrator",
		"--task", task,
		"--turn-id", "turn-transcript",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if reply != "Bonjour, c'est noté." {
		t.Fatalf("seed reply = %q", reply)
	}

	transcript := state.ReadTranscript(discardLogger(), state.TranscriptPath(partDir, "orchestrator"), 0)
	if len(transcript) != 2 ||
		transcript[0].Role != "user" ||
		transcript[0].Text != task ||
		transcript[1].Role != "assistant" ||
		transcript[1].Text != reply {
		t.Fatalf("daemon seed transcript = %+v, want exact user/assistant turn", transcript)
	}
}
