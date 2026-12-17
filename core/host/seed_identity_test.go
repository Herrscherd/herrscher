package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type dispatcherFunc func(context.Context, []string) (string, error)

func textDispatch(reg *cli.Registry) dispatcherFunc {
	return func(ctx context.Context, argv []string) (string, error) {
		return cli.Plain(reg.Dispatch(ctx, argv))
	}
}

func (f dispatcherFunc) Dispatch(ctx context.Context, argv []string) (string, error) {
	return f(ctx, argv)
}

func TestResolveTurnIDPreservesSuppliedValueExactly(t *testing.T) {
	const supplied = "request-01_alpha.beta~v2"
	got, err := resolveTurnID(supplied, true)
	if err != nil {
		t.Fatal(err)
	}
	if got != supplied {
		t.Fatalf("resolved turn id = %q, want exact %q", got, supplied)
	}
}

func TestResolveTurnIDGeneratesUniqueSafeValuesWhenOmitted(t *testing.T) {
	first, err := resolveTurnID("", false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := resolveTurnID("", false)
	if err != nil {
		t.Fatal(err)
	}
	if first == "" || second == "" || first == second {
		t.Fatalf("generated ids = %q, %q; want non-empty distinct values", first, second)
	}
	if got, err := resolveTurnID(first, true); err != nil || got != first {
		t.Fatalf("generated id is not accepted as safe: got=%q err=%v", got, err)
	}
}

func TestResolveTurnIDRejectsInvalidSuppliedValues(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{name: "empty", value: ""},
		{name: "blank", value: " \t "},
		{name: "space", value: "two words"},
		{name: "slash", value: "turn/one"},
		{name: "looks like next flag", value: "--other"},
		{name: "too long", value: strings.Repeat("a", 129)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resolveTurnID(tt.value, true)
			var typed *TurnIDError
			if !errors.As(err, &typed) {
				t.Fatalf("resolveTurnID(%q) error = %T %v, want *TurnIDError", tt.value, err, err)
			}
			if !strings.Contains(err.Error(), "turn-id") {
				t.Fatalf("error %q does not name turn-id", err)
			}
		})
	}
}

type identitySeedBackend struct{}

func (identitySeedBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	onEvent(contracts.BackendEvent{Kind: "tool", Tool: "inspect", Detail: "state"})
	return "seeded", nil
}
func (identitySeedBackend) Close() error { return nil }

type delegateSeedBackend struct{}

func (delegateSeedBackend) Respond(_ context.Context, _ contracts.Prompt, _ func(contracts.BackendEvent)) (string, error) {
	return "Je délègue.\n⟢ delegate: roblox-scripter -> Inspecte PlayerNameTags en lecture seule.", nil
}
func (delegateSeedBackend) Close() error { return nil }

type reentrantSeedCoordinator struct {
	*recordingCoord

	hub *hub
}

func (c *reentrantSeedCoordinator) Delegate(_ context.Context, req contracts.DelegateRequest) (string, error) {
	if !c.hub.dispatchMu.TryLock() {
		return "", errors.New("session seed retained dispatchMu during nested coordination")
	}
	c.hub.dispatchMu.Unlock()
	c.delegates = append(c.delegates, req)
	return "orchestrator-roblox-scripter-9", nil
}

func identitySeedRegistry(t *testing.T) (*cli.Registry, state.Session, *[]contracts.Event, context.Context) {
	t.Helper()
	approvalTab := newApprovalTable(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	ctx := context.Background()
	dir := t.TempDir()
	isolateSeedAgent(t, dir, "reviewer")
	path := filepath.Join(dir, "state.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel", Agent: "reviewer"}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("solo")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildRegistry(ctx, Deps{}, Options{Runtime: testRuntime(t), StatePath: path}, st, sup, "", nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}

	var events []contracts.Event
	ctx = withOneShotSeedRuntime(ctx, oneShotSeedRuntime{
		desk:        seedDesk(t),
		persists:    newPersistWrites(),
		messages:    newHostMessages(),
		cliMessages: clitext.NewMessages(),
		backend: func(context.Context, state.Session) (contracts.Backend, error) {
			return identitySeedBackend{}, nil
		},
		publish: func(_ string, event contracts.Event) { events = append(events, event) },
	})
	return reg, sess, &events, ctx
}

const commandGuard = 30 * time.Second

func dispatchCommandPipe(ctx context.Context, t *testing.T, disp dispatcher, argv []string) cmdResponse {
	t.Helper()
	server, client := net.Pipe()
	defer closeRead(client)
	done := make(chan struct{})
	go func() {
		handleCommandConn(ctx, server, disp, defaultCommandReadTimeout)
		close(done)
	}()

	request, err := json.Marshal(cmdRequest{Argv: argv})
	if err != nil {
		t.Fatal(err)
	}
	if _, writeErr := client.Write(append(request, '\n')); writeErr != nil {
		t.Fatal(writeErr)
	}
	logCleanup(client.SetReadDeadline(time.Now().Add(commandGuard)))
	line, err := bufio.NewReader(client).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read command response: %v", err)
	}
	var response cmdResponse
	if err := json.Unmarshal(line, &response); err != nil {
		t.Fatalf("unmarshal command response %q: %v", line, err)
	}
	<-done
	return response
}

func assertSeedEventIdentity(t *testing.T, events []contracts.Event, sess state.Session, turnID string) {
	t.Helper()
	if len(events) != 3 {
		t.Fatalf("seed events = %+v, want human/status/reply", events)
	}
	wantTypes := []string{eventwire.EventHuman, eventwire.EventStatus, eventwire.EventReply}
	for i := range events {
		event := events[i]
		if event.T != wantTypes[i] {
			t.Fatalf("event %d type = %q, want %q", i, event.T, wantTypes[i])
		}
		assertTurnIdentity(t, event, sess.Incarnation, turnID, sess.Agent)
	}
}

func TestSeedTurnIDRoundTripsThroughShellAndCommandSocket(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	reg, sess, events, ctx := identitySeedRegistry(t)

	const shellTurnID = "shell.turn-01"
	out, err := cli.Plain(reg.Dispatch(ctx, []string{
		"session", "seed", "--name", "solo", "--task", "first", "--turn-id", shellTurnID,
	}))
	if err != nil || out != "seeded" {
		t.Fatalf("shell seed = %q, %v", out, err)
	}
	assertSeedEventIdentity(t, append([]contracts.Event(nil), (*events)...), sess, shellTurnID)

	*events = nil
	const socketTurnID = "socket_turn-02"
	response := dispatchCommandPipe(ctx, t, textDispatch(reg), []string{
		"session", "seed", "--name", "solo", "--task", "second", "--turn-id", socketTurnID,
	})
	if response.Err != nil {
		t.Fatalf("socket seed error = %q", *response.Err)
	}
	if response.Ok == nil || *response.Ok != "seeded" {
		t.Fatalf("socket seed response = %+v", response)
	}
	assertSeedEventIdentity(t, *events, sess, socketTurnID)
}

func TestDaemonSeedCoordinatesPersistsAndDoesNotHoldDispatchLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	approvalTab := newApprovalTable(io.Discard)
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
	reg, _, err := buildRegistry(ctx, Deps{}, Options{Runtime: testRuntime(t), StatePath: statePath}, st, sup, "", nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	h := newHub(st, sup, nil, partDir, reg, nil, approvalTab, sessionTab, noConnectorVerbs)
	h.runtime = isolatedRuntimeDir(t)
	coord := &reentrantSeedCoordinator{recordingCoord: &recordingCoord{}, hub: h}
	h.coordinator = coord
	h.desk = hubDesk(st, approvalTab, sessionTab)

	var events []contracts.Event
	h.eventPublisher = func(_ string, event contracts.Event) {
		events = append(events, event)
	}
	h.seedBackend = func(context.Context, state.Session) (contracts.Backend, error) {
		return delegateSeedBackend{}, nil
	}

	reply, err := cli.Plain(h.Dispatch(WithLocalOperator(ctx), []string{
		"session", "seed",
		"--name", "orchestrator",
		"--task", "Délègue une inspection strictement en lecture seule.",
		"--turn-id", "turn-live-safe",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if reply != "Je délègue.\n⟢ delegate: roblox-scripter -> Inspecte PlayerNameTags en lecture seule." {
		t.Fatalf("seed reply = %q", reply)
	}
	if len(coord.delegates) != 1 {
		t.Fatalf("delegate calls = %+v, want exactly one", coord.delegates)
	}

	var terminal *contracts.Event
	for i := range events {
		if events[i].T == eventwire.EventReply && events[i].Done {
			terminal = &events[i]
		}
	}
	if terminal == nil || terminal.Coordination == nil {
		t.Fatalf("terminal seed event coordination = %+v, want delegated outcome", terminal)
	}
	if terminal.Coordination.Kind != "delegated" ||
		terminal.Coordination.SourceSession != "orchestrator" ||
		terminal.Coordination.TargetSession != "orchestrator-roblox-scripter-9" ||
		terminal.Coordination.Agent != "roblox-scripter" {
		t.Fatalf("terminal coordination = %+v", terminal.Coordination)
	}

	transcript := state.ReadTranscript(discardLogger(), state.TranscriptPath(partDir, "orchestrator"), 0)
	if len(transcript) != 2 ||
		transcript[0].Role != "user" ||
		transcript[0].Text != "Délègue une inspection strictement en lecture seule." ||
		transcript[1].Role != "assistant" ||
		transcript[1].Text != reply {
		t.Fatalf("daemon seed transcript = %+v, want exact user/assistant turn", transcript)
	}
}

func TestSeedCommandSocketReportsInvalidTurnIDClearly(t *testing.T) {
	reg, _, _, ctx := identitySeedRegistry(t)
	response := dispatchCommandPipe(ctx, t, textDispatch(reg), []string{
		"session", "seed", "--name", "solo", "--task", "bad", "--turn-id", "not safe",
	})
	if response.Err == nil || !strings.Contains(*response.Err, "invalid turn-id") {
		t.Fatalf("socket invalid turn id response = %+v", response)
	}
}

func TestSeedRequiresValueAfterTurnIDFlag(t *testing.T) {
	reg, _, _, ctx := identitySeedRegistry(t)

	if _, err := reg.Dispatch(context.Background(), []string{
		"session", "seed", "--name", "solo", "--task", "bad", "--turn-id",
	}); err == nil || !strings.Contains(err.Error(), "flag --turn-id needs a value") {
		t.Fatalf("shell valueless turn-id error = %v", err)
	}

	response := dispatchCommandPipe(ctx, t, textDispatch(reg), []string{
		"session", "seed", "--name", "solo", "--task", "bad", "--turn-id",
	})
	if response.Err == nil || !strings.Contains(*response.Err, "flag --turn-id needs a value") {
		t.Fatalf("socket valueless turn-id response = %+v", response)
	}
}

func isolateSeedAgent(t *testing.T, dir, agent string) {
	t.Helper()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	if err := os.MkdirAll(filepath.Join(dir, "agents", agent), 0o700); err != nil {
		t.Fatal(err)
	}
}
