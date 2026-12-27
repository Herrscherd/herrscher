package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

func textDispatch(reg *cli.Registry) daemontest.DispatcherFunc {
	return func(ctx context.Context, argv []string) (string, error) {
		return dispatchText(ctx, reg, argv)
	}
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

func identitySeedRegistry(t *testing.T) (*cli.Registry, state.Session, *[]contracts.Event, context.Context) {
	t.Helper()
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx := context.Background()
	dir := t.TempDir()
	isolateSeedAgent(t, dir, "reviewer")
	path := filepath.Join(dir, "state.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel", Agent: "reviewer"}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("solo")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: path}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}

	var events []contracts.Event
	ctx = withOneShotSeedRuntime(ctx, func() oneShotSeedRuntime {
		return oneShotSeedRuntime{
			asked:    seedDesk(t),
			persists: newPersistWrites(),
			messages: clitext.NewMessages(),
			memories: memorylink.NewLocal(clitext.NewMessages()),
			backend: func(context.Context, state.Session) (contracts.Backend, error) {
				return identitySeedBackend{}, nil
			},
			publish: func(_ string, event contracts.Event) { events = append(events, event) },
		}
	})
	return reg, sess, &events, ctx
}

const commandGuard = 30 * time.Second

func dispatchCommandPipe(ctx context.Context, t *testing.T, disp daemonsocket.Dispatcher, argv []string) protocol.CommandResponse {
	t.Helper()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	done := make(chan struct{})
	go func() {
		(&daemonsocket.Server{Commands: disp}).Answer(ctx, server)
		close(done)
	}()

	request, err := json.Marshal(protocol.CommandRequest{Argv: argv})
	if err != nil {
		t.Fatal(err)
	}
	if _, writeErr := client.Write(append(request, '\n')); writeErr != nil {
		t.Fatal(writeErr)
	}
	obs.LogCleanup(client.SetReadDeadline(time.Now().Add(commandGuard)))
	line, err := bufio.NewReader(client).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read command response: %v", err)
	}
	var response protocol.CommandResponse
	if err := json.Unmarshal(line, &response); err != nil {
		t.Fatalf("unmarshal command response %q: %v", line, err)
	}
	<-done
	return response
}

func turnEventsOnly(events []contracts.Event) []contracts.Event {
	kept := make([]contracts.Event, 0, len(events))
	for idx := range events {
		if events[idx].T != eventwire.EventQueue {
			kept = append(kept, events[idx])
		}
	}
	return kept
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
	out, err := dispatchText(ctx, reg, []string{
		"session", "seed", "--name", "solo", "--task", "first", "--turn-id", shellTurnID,
	})
	if err != nil || out != "seeded" {
		t.Fatalf("shell seed = %q, %v", out, err)
	}
	assertSeedEventIdentity(t, turnEventsOnly(append([]contracts.Event(nil), (*events)...)), sess, shellTurnID)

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
	assertSeedEventIdentity(t, turnEventsOnly(*events), sess, socketTurnID)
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
