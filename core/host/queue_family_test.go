package host

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/live"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type queueFixture struct {
	t   *testing.T
	reg *cli.Registry
}

func newQueueFixture(t *testing.T) (*queueFixture, *backlog.Backlog) {
	t.Helper()
	driver := testDriver(driverNeeds{name: "api", queueCapacity: 8, enqueueTimeout: time.Second})
	return newQueueFixtureFor(t, driver), driver.Backlog
}

func newQueueFixtureFor(t *testing.T, driver *live.Session) *queueFixture {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "api"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register(driver)
	reg := newRegistry(clitext.NewMessages())
	family := queueFamily{store: store, sessions: sessions, messages: clitext.NewMessages(), lang: fixedLanguage(i18n.English)}
	if err := mountQueueFamily(reg, family); err != nil {
		t.Fatalf("mount queue: %v", err)
	}
	return &queueFixture{t: t, reg: reg}
}

func (f *queueFixture) run(args ...string) (string, error) {
	f.t.Helper()
	return dispatchText(WithLocalOperator(f.t.Context()), f.reg, args)
}

func TestQueueListShowsEachWaitingMessageWithItsIdentifier(t *testing.T) {
	fx, queue := newQueueFixture(t)
	mustPush(t, queue, backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: "leo", Origin: "terminal", Text: "reprends ici", Attachments: []string{"a.png"}}})
	id := queue.Waiting()[0].ID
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
	mustPush(t, queue, backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "avant"}})
	mustPush(t, queue, backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "à retirer"}})
	ids := []string{queue.Waiting()[0].ID, queue.Waiting()[1].ID}
	if out, err := fx.run("queue", "edit", "--name", "api", "--id", ids[0], "--text", "après"); err != nil || out == "" {
		t.Fatalf("queue edit: %v", err)
	}
	if out, err := fx.run("queue", "drop", "--name", "api", "--id", ids[1]); err != nil || out == "" {
		t.Fatalf("queue drop: %v", err)
	}
	got, ok := queue.Next()
	if !ok || got.Event.Text != "après" {
		t.Fatalf("the turn takes %q ok=%t, want the edited message", got.Event.Text, ok)
	}
	if queue.Len() != 0 {
		t.Fatal("the dropped message is still in the queue")
	}
}

func TestQueueRefusesAnIdentifierTheTurnAlreadyTookWithATypedError(t *testing.T) {
	fx, queue := newQueueFixture(t)
	mustPush(t, queue, backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "pris"}})
	id := queue.Waiting()[0].ID
	mustTake(t, queue)
	out, err := fx.run("queue", "drop", "--name", "api", "--id", id)
	if out != "" {
		t.Fatalf("a refused command answered %q", out)
	}
	if !errors.Is(err, turnqueue.ErrNotWaiting) {
		t.Fatalf("drop after the take = %v, want turnqueue.ErrNotWaiting", err)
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
	mustPush(t, queue, backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: "seed", Text: "tâche"}, MustRun: true})
	id := queue.Waiting()[0].ID
	out, err := fx.run("queue", "drop", "--name", "api", "--id", id)
	if out != "" {
		t.Fatalf("a refused command answered %q", out)
	}
	if !errors.Is(err, turnqueue.ErrGuaranteed) {
		t.Fatalf("drop of a guaranteed message = %v, want turnqueue.ErrGuaranteed", err)
	}
	if !strings.Contains(err.Error(), "cannot be dropped") {
		t.Fatalf("the refusal %q does not carry its catalog text", err)
	}
	if queue.Len() != 1 {
		t.Fatal("the refused seed left the queue")
	}
}
