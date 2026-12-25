package host

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type instructedStage struct {
	last string
}

func (s *instructedStage) Compact(_ context.Context, req contracts.CompactRequest, _ func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	s.last = req.Instruction
	return contracts.CompactResult{}, nil
}

type compactCmd struct {
	store        *state.State
	sessions     *sessionTable
	queue        *turnqueue.Queue[queued]
	instructions *instructedStage
}

func compactCmdFixture(t *testing.T, vendor string) compactCmd {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "api", Vendor: vendor}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	queue := testQueue(1)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := delivering(&sessionDriver{
		audience:       followedBy(),
		messages:       clitext.NewMessages(),
		persists:       newPersistWrites(),
		name:           "api",
		terms:          func() modelcatalog.Terms { return modelcatalog.Terms{Vendor: vendor} },
		queue:          queue,
		enqueueTimeout: time.Second,
	})
	instructions := new(instructedStage)
	driver.compactWith(policyOf(t, withStage(compactSettings(compaction.DefaultPercent, "oak"), "oak", instructions)), neverCompacted)
	sessions.register("api", driver)
	return compactCmd{store: store, sessions: sessions, queue: queue, instructions: instructions}
}

func (c compactCmd) runQueued(t *testing.T) string {
	t.Helper()
	c.sessions.lookup("api").compaction.Manual(t.Context())
	return c.instructions.last
}

func TestCompactQueuesAManualCompactionWithItsInstruction(t *testing.T) {
	cmd := compactCmdFixture(t, backendfixture.Kind)
	input := contracts.Input{Args: map[string]string{paramName: "api", "instruction": "garde les décisions", "origin": "terminal"}}

	if _, err := compactSession(WithLocalOperator(context.Background()), clitext.NewMessages(), i18n.French, cmd.store, cmd.sessions, input); err != nil {
		t.Fatalf("compactSession: %v", err)
	}
	got, _ := cmd.queue.Take()
	if got.ev.T != eventwire.EventCompactNow {
		t.Fatalf("queued event = %q, want %q", got.ev.T, eventwire.EventCompactNow)
	}
	if instruction := cmd.runQueued(t); instruction != "garde les décisions" {
		t.Fatalf("queued instruction = %q, want the typed one", instruction)
	}
	if got.origin.Gateway != "terminal" {
		t.Fatalf("origin gateway = %q, want terminal", got.origin.Gateway)
	}
}

func TestCompactRefusesBackendWithoutCompactor(t *testing.T) {
	cmd := compactCmdFixture(t, "thirdkind")
	input := contracts.Input{Args: map[string]string{paramName: "api"}}

	_, err := compactSession(context.Background(), clitext.NewMessages(), i18n.French, cmd.store, cmd.sessions, input)
	if !errors.Is(err, compaction.ErrUnsupported) {
		t.Fatalf("compactSession error = %v, want compaction.ErrUnsupported", err)
	}
	if cmd.queue.Len() != 0 {
		t.Fatalf("a refused compaction must not reach the turn queue")
	}
}

func TestCompactUnknownSession(t *testing.T) {
	cmd := compactCmdFixture(t, backendfixture.Kind)
	input := contracts.Input{Args: map[string]string{paramName: "ghost"}}

	if _, err := compactSession(context.Background(), clitext.NewMessages(), i18n.French, cmd.store, cmd.sessions, input); err == nil {
		t.Fatal("compactSession on an unknown session must fail")
	}
}

func TestEmptyCompactRequestKeepsTheQueuedInstruction(t *testing.T) {
	cmd := compactCmdFixture(t, backendfixture.Kind)
	ctx := context.Background()
	focus := contracts.Input{Args: map[string]string{paramName: "api", "instruction": "focus sur l'API"}}
	empty := contracts.Input{Args: map[string]string{paramName: "api"}}
	if _, err := compactSession(ctx, clitext.NewMessages(), i18n.French, cmd.store, cmd.sessions, focus); err != nil {
		t.Fatalf("first request: %v", err)
	}
	out, err := compactSession(ctx, clitext.NewMessages(), i18n.French, cmd.store, cmd.sessions, empty)
	if err != nil {
		t.Fatalf("empty request: %v", err)
	}
	if want := "compaction de \"api\" déjà en file : fusionnée avec la demande en attente, la consigne en file est conservée"; out != want {
		t.Fatalf("empty request reply = %q, want %q", out, want)
	}
	mustTake(t, cmd.queue)
	if got := cmd.runQueued(t); got != "focus sur l'API" {
		t.Fatalf("instruction after an empty request = %q, want the queued one kept", got)
	}
}

func TestCompactRequestsForOneSessionAreMerged(t *testing.T) {
	cmd := compactCmdFixture(t, backendfixture.Kind)
	ctx := context.Background()
	request := func(instruction string) contracts.Input {
		return contracts.Input{Args: map[string]string{paramName: "api", "instruction": instruction}}
	}
	if out, err := compactSession(ctx, clitext.NewMessages(), i18n.French, cmd.store, cmd.sessions, request("first")); err != nil || out != "" {
		t.Fatalf("first request = %q, %v, want no output and no error", out, err)
	}
	out, err := compactSession(ctx, clitext.NewMessages(), i18n.French, cmd.store, cmd.sessions, request("latest"))
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	if out == "" {
		t.Fatal("second request was queued again without telling the operator it was merged")
	}
	if n := cmd.queue.Len(); n != 1 {
		t.Fatalf("queue holds %d compactions for one session, want 1", n)
	}
	mustTake(t, cmd.queue)
	if got := cmd.runQueued(t); got != "latest" {
		t.Fatalf("instruction taken = %q, want the most recent one %q", got, "latest")
	}
	if _, err := compactSession(ctx, clitext.NewMessages(), i18n.French, cmd.store, cmd.sessions, request("after")); err != nil {
		t.Fatalf("request after the queued one ran: %v", err)
	}
	if n := cmd.queue.Len(); n != 1 {
		t.Fatalf("a request after the pending one was taken queued %d items, want 1", n)
	}
}
