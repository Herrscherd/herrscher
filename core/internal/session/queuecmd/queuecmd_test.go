package queuecmd

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/livetest"
)

type stage struct {
	t     *testing.T
	reg   *cli.Registry
	queue *backlog.Backlog
	child *backlog.Backlog
	api   *live.Session
}

func routedToWorker(_ context.Context, _, text string, attached bool) (mention.Route, bool, error) {
	rest, routed := strings.CutPrefix(text, "@worker ")
	if attached && text == "@worker" {
		return mention.Route{Child: "worker"}, true, nil
	}
	return mention.Route{Child: "worker", Text: rest}, routed, nil
}

func newStage(t *testing.T) stage {
	t.Helper()
	api := livetest.Session("api", func(*live.Needs) {})
	worker := livetest.Session("worker", func(*live.Needs) {})
	messages := clitext.NewMessages()
	family, err := Family(Needs{
		Messages: messages,
		Language: func() i18n.Language { return i18n.English },
		Recorded: func(name string) bool { return name == "api" || name == "asleep" },
		Live:     livetest.Table(api, worker),
		Mentions: routedToWorker,
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(messages)
	if err := reg.MountNative(family); err != nil {
		t.Fatal(err)
	}
	return stage{t: t, reg: reg, queue: api.Backlog, child: worker.Backlog, api: api}
}

func (s stage) run(args ...string) (string, error) {
	s.t.Helper()
	ctx := authz.WithPrincipal(s.t.Context(), authz.Principal{ID: authz.LocalPrincipal})
	result, err := s.reg.Dispatch(ctx, append([]string{"queue"}, args...))
	return cli.Render(clitext.NewMessages(), result, err, s.reg.WantsJSON(append([]string{"queue"}, args...)), i18n.English)
}

func (s stage) refused(want error, args ...string) string {
	s.t.Helper()
	out, err := s.run(args...)
	if out != "" {
		s.t.Fatalf("a refused command answered %q", out)
	}
	if !errors.Is(err, want) {
		s.t.Fatalf("queue %v = %v, want %v", args, err, want)
	}
	return err.Error()
}

func (s stage) wait(item backlog.Item) string {
	s.t.Helper()
	if err := s.queue.Submit(s.t.Context(), item); err != nil {
		s.t.Fatal(err)
	}
	waiting := s.queue.Waiting()
	return waiting[len(waiting)-1].ID
}

func typed(text string, attachments ...string) backlog.Item {
	return backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "leo", Origin: "terminal", Text: text, Attachments: attachments}}}
}

func TestListShowsEachWaitingMessageWithItsIdentifier(t *testing.T) {
	scene := newStage(t)
	id := scene.wait(typed("reprends ici", "a.png"))
	out, err := scene.run("list", "--name", "api")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{id, "leo", "terminal", "reprends ici"} {
		if !strings.Contains(out, want) {
			t.Fatalf("queue list = %q, want it to show %q", out, want)
		}
	}
	raw, err := scene.run("list", "--name", "api", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var views []waitingMessage
	if err := json.Unmarshal([]byte(raw), &views); err != nil {
		t.Fatalf("queue list --json is not JSON: %v: %q", err, raw)
	}
	if len(views) != 1 || views[0].ID != id || views[0].Origin != "terminal" || views[0].Attachments != 1 || views[0].Preview != "reprends ici" || views[0].Since == "" {
		t.Fatalf("queue list --json = %+v, want the message with id, origin, time, preview and one attachment", views)
	}
}

func TestListSaysThatNothingWaits(t *testing.T) {
	scene := newStage(t)
	for _, name := range []string{"api", "asleep"} {
		want := clitext.For(i18n.English).Text(clitext.QueueListEmpty, clitext.Params{clitext.ParamName: name})
		if out, err := scene.run("list", "--name", name); err != nil || out != want {
			t.Fatalf("queue list of %s = %q, %v, want %q", name, out, err, want)
		}
	}
}

func TestDropAndEditActOnTheMessageNamedByItsIdentifier(t *testing.T) {
	scene := newStage(t)
	edited, dropped := scene.wait(typed("avant")), scene.wait(typed("à retirer"))
	if out, err := scene.run("edit", "--name", "api", "--id", edited, "--text", "après"); err != nil || out == "" {
		t.Fatalf("queue edit = %q, %v", out, err)
	}
	if out, err := scene.run("drop", "--name", "api", "--id", dropped); err != nil || out == "" {
		t.Fatalf("queue drop = %q, %v", out, err)
	}
	got, ok := scene.queue.Next()
	if !ok || eventview.Of(got.Event).Text != "après" {
		t.Fatalf("the turn takes %q ok=%t, want the edited message", eventview.Of(got.Event).Text, ok)
	}
	if scene.queue.Len() != 0 {
		t.Fatal("the dropped message is still in the queue")
	}
}

func TestAMessageEditedToMentionASubAgentMovesToIt(t *testing.T) {
	scene := newStage(t)
	plain, attached := scene.wait(typed("avant")), scene.wait(typed("vois", "a.png"))
	if _, err := scene.run("edit", "--name", "api", "--id", plain, "--text", "@worker relis"); err != nil {
		t.Fatal(err)
	}
	if _, err := scene.run("edit", "--name", "api", "--id", attached, "--text", "@worker"); err != nil {
		t.Fatal(err)
	}
	if scene.queue.Len() != 0 {
		t.Fatalf("%d messages still wait for the session they left", scene.queue.Len())
	}
	moved := scene.child.Waiting()
	if len(moved) != 2 || moved[0].Text != "relis" || moved[0].Author != "leo" || moved[1].Text != "" || moved[1].Attachments != 1 {
		t.Fatalf("the sub-agent received %+v, want both messages without the mention", moved)
	}
}

func TestAMessageThatNoLongerWaitsIsRefusedByItsIdentifier(t *testing.T) {
	scene := newStage(t)
	id := scene.wait(typed("pris"))
	if _, ok := scene.queue.Next(); !ok {
		t.Fatal("the message did not wait")
	}
	for _, args := range [][]string{
		{"drop", "--name", "api", "--id", id},
		{"edit", "--name", "api", "--id", id, "--text", "après"},
		{"edit", "--name", "api", "--id", id, "--text", "@worker relis"},
		{"drop", "--name", "asleep", "--id", id},
		{"edit", "--name", "asleep", "--id", id, "--text", "après"},
	} {
		if told := scene.refused(turnqueue.ErrNotWaiting, args...); !strings.Contains(told, id) {
			t.Fatalf("the refusal %q does not name the message %q", told, id)
		}
	}
}

func TestTheQueueOfAnUnknownSessionIsNotFound(t *testing.T) {
	scene := newStage(t)
	for _, args := range [][]string{
		{"list", "--name", "ghost"},
		{"drop", "--name", "ghost", "--id", "m1"},
		{"edit", "--name", "ghost", "--id", "m1", "--text", "après"},
	} {
		out, err := scene.run(args...)
		if missing, ok := errors.AsType[*roster.NotFoundError](err); !ok || missing.Name != "ghost" || out != "" {
			t.Fatalf("queue %v = %q, %v, want the session reported as missing", args, out, err)
		}
	}
}

func TestAGuaranteedMessageIsNotDropped(t *testing.T) {
	scene := newStage(t)
	seed := typed("tâche")
	seed.MustRun = true
	id := scene.wait(seed)
	if told := scene.refused(turnqueue.ErrGuaranteed, "drop", "--name", "api", "--id", id); !strings.Contains(told, "cannot be dropped") {
		t.Fatalf("the refusal %q does not carry its catalogue text", told)
	}
	if scene.queue.Len() != 1 {
		t.Fatal("the refused seed left the queue")
	}
}

func TestAHandoffIsNotDropped(t *testing.T) {
	scene := newStage(t)
	if err := scene.api.Engine.Seed("tâche de spawn", backlog.Handoff{Delegated: true}); err != nil {
		t.Fatalf("handoff refused on an empty queue: %v", err)
	}
	scene.refused(turnqueue.ErrGuaranteed, "drop", "--name", "api", "--id", scene.queue.Waiting()[0].ID)
	if waiting := scene.queue.Len(); waiting != 1 {
		t.Fatalf("the refused handoff left the queue with %d entries, want 1", waiting)
	}
}

func TestAnAwaitedSeedIsNotDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		scene := newStage(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := scene.queue.Ask(ctx, backlog.Seed{Task: "tâche attendue", TurnID: "turn-7"})
			done <- err
		}()
		synctest.Wait()
		if scene.queue.Len() != 1 {
			t.Fatal("the awaited seed never reached the queue")
		}
		scene.refused(turnqueue.ErrGuaranteed, "drop", "--name", "api", "--id", scene.queue.Waiting()[0].ID)
		cancel()
		if err := <-done; !errors.Is(err, backlog.ErrTimeout) {
			t.Fatalf("awaited seed after cancel = %v, want backlog.ErrTimeout", err)
		}
	})
}
