package sessioncmd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/oneshot"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
)

type oneShots struct {
	getenv func(string) string
	asked  []OneShot
	reply  string
	err    error
}

func (o *oneShots) seed(t *testing.T, line ...string) (string, error) {
	t.Helper()
	getenv := o.getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	declare := func(messages *clitext.Messages, name func(verb string) contracts.Name) contracts.LeafNode {
		return Seed(name, SeedNeeds{Messages: messages, Limit: time.Minute, Getenv: getenv, Ask: o.ask})
	}
	return run(t, declare, i18n.English, append([]string{verbSeed}, line...)...)
}

func (o *oneShots) ask(_ context.Context, asked OneShot) (string, error) {
	o.asked = append(o.asked, asked)
	return o.reply, o.err
}

func TestASeedAnswersTheReplyOfItsTurn(t *testing.T) {
	shots := &oneShots{reply: "fait"}
	out, err := shots.seed(t, "--name", "solo", "--task", "vérifie", "--turn-id", "turn-1", "--timeout", "5m")
	if err != nil {
		t.Fatal(err)
	}
	if out != "fait" {
		t.Fatalf("answer = %q, want the reply alone", out)
	}
	want := []OneShot{{Session: "solo", Task: "vérifie", TurnID: "turn-1", Timeout: 5 * time.Minute}}
	if !slices.Equal(shots.asked, want) {
		t.Fatalf("asked %+v, want %+v", shots.asked, want)
	}
}

func TestASeedInJSONNamesItsSession(t *testing.T) {
	shots := &oneShots{reply: "fait"}
	out, err := shots.seed(t, "--name", "solo", "--task", "vérifie", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"reply":"fait","session":"solo"}`; !strings.Contains(strings.Join(strings.Fields(out), ""), want) {
		t.Fatalf("answer = %s, want %s", out, want)
	}
}

func TestASeedWithoutATurnIDGetsANewOneAndTheDefaultTimeout(t *testing.T) {
	shots := &oneShots{}
	for range 2 {
		if _, err := shots.seed(t, "--name", "solo", "--task", "vérifie"); err != nil {
			t.Fatal(err)
		}
	}
	first, second := shots.asked[0], shots.asked[1]
	if _, err := turn.ParseID(first.TurnID); err != nil || first.TurnID == second.TurnID {
		t.Fatalf("turn ids = %q, %q, want two valid distinct ones", first.TurnID, second.TurnID)
	}
	if first.Timeout != 0 {
		t.Fatalf("timeout = %v, want zero, which leaves the default", first.Timeout)
	}
}

func TestASeedTakesItsTimeoutFromTheEnvironment(t *testing.T) {
	shots := &oneShots{getenv: func(name string) string {
		if name == oneshot.EnvTimeout {
			return "45s"
		}
		return ""
	}}
	if _, err := shots.seed(t, "--name", "solo", "--task", "vérifie"); err != nil {
		t.Fatal(err)
	}
	if got := shots.asked[0].Timeout; got != 45*time.Second {
		t.Fatalf("timeout = %v, want the 45s of the environment", got)
	}
}

func TestASeedRefusesABadTurnIDBeforeABadTimeoutAndAsksNothing(t *testing.T) {
	shots := &oneShots{}
	_, err := shots.seed(t, "--name", "solo", "--task", "vérifie", "--turn-id", "not safe", "--timeout", "soon")
	if _, refused := errors.AsType[*turn.IDError](err); !refused {
		t.Fatalf("error = %v, want the turn id refused first", err)
	}
	if _, err := shots.seed(t, "--name", "solo", "--task", "vérifie", "--timeout", "soon"); err == nil {
		t.Fatal("an unreadable timeout was accepted")
	}
	if len(shots.asked) != 0 {
		t.Fatalf("asked %+v, want nothing after a refusal", shots.asked)
	}
}

func TestASeedReportsWhatStoppedItsTurn(t *testing.T) {
	stopped := errors.New("no model")
	if _, err := (&oneShots{err: stopped}).seed(t, "--name", "solo", "--task", "vérifie"); !errors.Is(err, stopped) {
		t.Fatalf("error = %v, want %v", err, stopped)
	}
}

func TestAOneShotIsAskedOfAnotherProcessWithItsWholeCommandLine(t *testing.T) {
	asked := OneShot{Session: "lead", Task: "read only", TurnID: "turn-1"}
	want := []string{"session", "seed", "--name", "lead", "--task", "read only", "--turn-id", "turn-1"}
	if got := asked.Argv(); !slices.Equal(got, want) {
		t.Fatalf("argv = %q, want %q", got, want)
	}
	asked.Timeout = 5 * time.Minute
	if got := asked.Argv(); !slices.Equal(got, append(want, "--timeout", "5m0s")) {
		t.Fatalf("argv = %q, want the timeout at the end", got)
	}
}
