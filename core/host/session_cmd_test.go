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
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func compactCmdFixture(t *testing.T, vendor string) (*state.State, *sessionTable, *turnqueue.Queue[queued]) {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "api", Vendor: vendor}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	queue := testQueue(1)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register("api", delivering(&sessionDriver{
		audience:       followedBy(),
		messages:       clitext.NewMessages(),
		persists:       newPersistWrites(),
		name:           "api",
		terms:          func() modelcatalog.Terms { return modelcatalog.Terms{Vendor: vendor} },
		queue:          queue,
		enqueueTimeout: time.Second,
		compaction:     compactPolicy(defaultCompactPercent),
	}))
	return store, sessions, queue
}

func TestCompactQueuesAManualCompactionWithItsInstruction(t *testing.T) {
	store, sessions, queue := compactCmdFixture(t, backendfixture.Kind)
	input := contracts.Input{Args: map[string]string{paramName: "api", "instruction": "garde les décisions", "origin": "terminal"}}

	if _, err := compactSession(WithLocalOperator(context.Background()), clitext.NewMessages(), i18n.French, store, sessions, input); err != nil {
		t.Fatalf("compactSession: %v", err)
	}
	got, _ := queue.Take()
	if got.ev.T != eventwire.EventCompactNow {
		t.Fatalf("queued event = %q, want %q", got.ev.T, eventwire.EventCompactNow)
	}
	if instruction := sessions.lookup("api").takeCompactInstruction(); instruction != "garde les décisions" {
		t.Fatalf("queued instruction = %q, want the typed one", instruction)
	}
	if got.origin.Gateway != "terminal" {
		t.Fatalf("origin gateway = %q, want terminal", got.origin.Gateway)
	}
}

func TestCompactRefusesBackendWithoutCompactor(t *testing.T) {
	store, sessions, queue := compactCmdFixture(t, "thirdkind")
	input := contracts.Input{Args: map[string]string{paramName: "api"}}

	_, err := compactSession(context.Background(), clitext.NewMessages(), i18n.French, store, sessions, input)
	if !errors.Is(err, errCompactUnsupported) {
		t.Fatalf("compactSession error = %v, want errCompactUnsupported", err)
	}
	if queue.Len() != 0 {
		t.Fatalf("a refused compaction must not reach the turn queue")
	}
}

func TestCompactUnknownSession(t *testing.T) {
	store, sessions, _ := compactCmdFixture(t, backendfixture.Kind)
	input := contracts.Input{Args: map[string]string{paramName: "ghost"}}

	if _, err := compactSession(context.Background(), clitext.NewMessages(), i18n.French, store, sessions, input); err == nil {
		t.Fatal("compactSession on an unknown session must fail")
	}
}

func TestEmptyCompactRequestKeepsTheQueuedInstruction(t *testing.T) {
	store, sessions, queue := compactCmdFixture(t, backendfixture.Kind)
	ctx := context.Background()
	focus := contracts.Input{Args: map[string]string{paramName: "api", "instruction": "focus sur l'API"}}
	empty := contracts.Input{Args: map[string]string{paramName: "api"}}
	if _, err := compactSession(ctx, clitext.NewMessages(), i18n.French, store, sessions, focus); err != nil {
		t.Fatalf("first request: %v", err)
	}
	out, err := compactSession(ctx, clitext.NewMessages(), i18n.French, store, sessions, empty)
	if err != nil {
		t.Fatalf("empty request: %v", err)
	}
	if want := "compaction de \"api\" déjà en file : fusionnée avec la demande en attente, la consigne en file est conservée"; out != want {
		t.Fatalf("empty request reply = %q, want %q", out, want)
	}
	mustTake(t, queue)
	if got := sessions.lookup("api").takeCompactInstruction(); got != "focus sur l'API" {
		t.Fatalf("instruction after an empty request = %q, want the queued one kept", got)
	}
}

func TestCompactRequestsForOneSessionAreMerged(t *testing.T) {
	store, sessions, queue := compactCmdFixture(t, backendfixture.Kind)
	ctx := context.Background()
	request := func(instruction string) contracts.Input {
		return contracts.Input{Args: map[string]string{paramName: "api", "instruction": instruction}}
	}
	if out, err := compactSession(ctx, clitext.NewMessages(), i18n.French, store, sessions, request("first")); err != nil || out != "" {
		t.Fatalf("first request = %q, %v, want no output and no error", out, err)
	}
	out, err := compactSession(ctx, clitext.NewMessages(), i18n.French, store, sessions, request("latest"))
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	if out == "" {
		t.Fatal("second request was queued again without telling the operator it was merged")
	}
	if n := queue.Len(); n != 1 {
		t.Fatalf("queue holds %d compactions for one session, want 1", n)
	}
	mustTake(t, queue)
	driver := sessions.lookup("api")
	if got := driver.takeCompactInstruction(); got != "latest" {
		t.Fatalf("instruction taken = %q, want the most recent one %q", got, "latest")
	}
	if _, err := compactSession(ctx, clitext.NewMessages(), i18n.French, store, sessions, request("after")); err != nil {
		t.Fatalf("request after the queued one ran: %v", err)
	}
	if n := queue.Len(); n != 1 {
		t.Fatalf("a request after the pending one was taken queued %d items, want 1", n)
	}
}

func TestCompactAcceptsCedarWhenItDeclaresCompactor(t *testing.T) {
	store, sessions, queue := compactCmdFixture(t, backendfixture.Kind)
	sessions.lookup("api").compaction.backends[backendfixture.Kind] = true
	input := contracts.Input{Args: map[string]string{paramName: "api"}}

	if _, err := compactSession(context.Background(), clitext.NewMessages(), i18n.French, store, sessions, input); err != nil {
		t.Fatalf("compactSession: %v", err)
	}
	if got, _ := queue.Take(); got.ev.T != eventwire.EventCompactNow {
		t.Fatalf("queued event = %q, want %q", got.ev.T, eventwire.EventCompactNow)
	}
}
