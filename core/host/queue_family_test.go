package host

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type queueFixture struct {
	t   *testing.T
	reg *cli.Registry
}

func newQueueFixture(t *testing.T) (*queueFixture, *inputQueue) {
	t.Helper()
	queue := newInputQueue(8)
	driver := &sessionDriver{name: "api", messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), queue: queue, enqueueTimeout: time.Second}
	return newQueueFixtureFor(t, driver), queue
}

func newQueueFixtureFor(t *testing.T, driver *sessionDriver) *queueFixture {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "api"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("api", driver)
	reg := newRegistry(clitext.NewMessages())
	family := queueFamily{store: store, sessions: sessions, cliMessages: clitext.NewMessages(), lang: fixedLanguage(i18n.English)}
	if err := mountQueueFamily(reg, family); err != nil {
		t.Fatalf("mount queue: %v", err)
	}
	return &queueFixture{t: t, reg: reg}
}

func (f *queueFixture) run(args ...string) (string, error) {
	f.t.Helper()
	res, err := f.reg.Dispatch(WithLocalOperator(f.t.Context()), args)
	if err != nil {
		return "", err
	}
	text, isText := res.Data().(string)
	if !isText {
		f.t.Fatalf("the command answered %T, want text", res.Data())
	}
	return text, nil
}

func TestQueueListShowsEachWaitingMessageWithItsIdentifier(t *testing.T) {
	fx, queue := newQueueFixture(t)
	mustPush(t, queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Origin: "terminal", Text: "reprends ici", Attachments: []string{"a.png"}}})
	id := queue.snapshot()[0].id
	out, err := fx.run("queue", "list", "--name", "api")
	if err != nil {
		t.Fatalf("queue list: %v", err)
	}
	for _, want := range []string{id, "leo", "terminal", "reprends ici"} {
		if !strings.Contains(out, want) {
			t.Fatalf("queue list = %q, want it to show %q", out, want)
		}
	}
	js, err := fx.run("queue", "list", "--name", "api", "--json")
	if err != nil {
		t.Fatalf("queue list --json: %v", err)
	}
	var views []queueView
	if err := json.Unmarshal([]byte(js), &views); err != nil {
		t.Fatalf("queue list --json is not JSON: %v: %q", err, js)
	}
	if len(views) != 1 || views[0].ID != id || views[0].Origin != "terminal" || views[0].Attachments != 1 || views[0].Preview != "reprends ici" || views[0].Since == "" {
		t.Fatalf("queue list --json = %+v, want the message with id, origin, time, preview and one attachment", views)
	}
}

func TestQueueDropAndEditActOnTheMessageNamedByItsIdentifier(t *testing.T) {
	fx, queue := newQueueFixture(t)
	mustPush(t, queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "avant"}})
	mustPush(t, queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "à retirer"}})
	ids := []string{queue.snapshot()[0].id, queue.snapshot()[1].id}
	if out, err := fx.run("queue", "edit", "--name", "api", "--id", ids[0], "--text", "après"); err != nil || out == "" {
		t.Fatalf("queue edit: %v", err)
	}
	if out, err := fx.run("queue", "drop", "--name", "api", "--id", ids[1]); err != nil || out == "" {
		t.Fatalf("queue drop: %v", err)
	}
	got, ok := queue.take()
	if !ok || got.ev.Text != "après" {
		t.Fatalf("the turn takes %q ok=%t, want the edited message", got.ev.Text, ok)
	}
	if queue.pending() != 0 {
		t.Fatal("the dropped message is still in the queue")
	}
}

func TestQueueRefusesAnIdentifierTheTurnAlreadyTookWithATypedError(t *testing.T) {
	fx, queue := newQueueFixture(t)
	mustPush(t, queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "pris"}})
	id := queue.snapshot()[0].id
	mustTake(t, queue)
	out, err := fx.run("queue", "drop", "--name", "api", "--id", id)
	if out != "" {
		t.Fatalf("a refused command answered %q", out)
	}
	if !errors.Is(err, errQueueNotWaiting) {
		t.Fatalf("drop after the take = %v, want errQueueNotWaiting", err)
	}
	if !strings.Contains(err.Error(), id) {
		t.Fatalf("the refusal %q does not name the message %q", err, id)
	}
}

func TestQueueListOnAnUnknownSessionIsNotFound(t *testing.T) {
	fx, _ := newQueueFixture(t)
	out, err := fx.run("queue", "list", "--name", "ghost")
	if out != "" {
		t.Fatalf("a refused command answered %q", out)
	}
	if _, ok := errors.AsType[*NotFoundError](err); !ok {
		t.Fatalf("queue list on an unknown session = %v, want a NotFoundError", err)
	}
}

func TestQueueDropOfAGuaranteedMessageIsRefusedWithItsCatalogText(t *testing.T) {
	fx, queue := newQueueFixture(t)
	mustPush(t, queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: authorSeed, Text: "tâche"}, guaranteed: true})
	id := queue.snapshot()[0].id
	out, err := fx.run("queue", "drop", "--name", "api", "--id", id)
	if out != "" {
		t.Fatalf("a refused command answered %q", out)
	}
	if !errors.Is(err, errQueueGuaranteedDrop) {
		t.Fatalf("drop of a guaranteed message = %v, want errQueueGuaranteedDrop", err)
	}
	if !strings.Contains(err.Error(), "cannot be dropped") {
		t.Fatalf("the refusal %q does not carry its catalog text", err)
	}
	if queue.pending() != 1 {
		t.Fatal("the refused seed left the queue")
	}
}
