package manager

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestDeliverHandoffWithoutRecordedTurnsSendsNothing(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "none.jsonl")
	seeded := false
	ok := DeliverHandoff(t.Context(), quietLog(), func(string, string) bool {
		seeded = true
		return true
	}, nil, transcript, "alpha")
	if !ok || seeded {
		t.Fatalf("ok = %v seeded = %v, a session without turns has nothing to hand over", ok, seeded)
	}
}

func TestDeliverHandoffSendsTheEarlierTurnsToTheSession(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "alpha.jsonl")
	for _, entry := range entries(2) {
		if err := state.AppendTranscript(quietLog(), transcript, entry); err != nil {
			t.Fatal(err)
		}
	}
	var seeds []string
	ok := DeliverHandoff(t.Context(), quietLog(), func(name, task string) bool {
		seeds = append(seeds, name+"|"+task)
		return true
	}, nil, transcript, "alpha")
	if !ok || len(seeds) != 1 {
		t.Fatalf("ok = %v seeds = %d, want one delivery", ok, len(seeds))
	}
	name, task, _ := strings.Cut(seeds[0], "|")
	if name != "alpha" || !strings.Contains(task, "msgA") || !strings.Contains(task, "msgB") {
		t.Fatalf("seed = %q, want the earlier turns for alpha", seeds[0])
	}
}

func TestDeliverHandoffGivesUpWhenTheSessionNeverTakesIt(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "alpha.jsonl")
	if err := state.AppendTranscript(quietLog(), transcript, entries(1)[0]); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var attempts []string
	ok := DeliverHandoff(ctx, quietLog(), func(name, _ string) bool {
		attempts = append(attempts, name)
		return false
	}, nil, transcript, "alpha")
	if ok || !slices.Equal(attempts, []string{"alpha"}) {
		t.Fatalf("ok = %v attempts = %v, a refused seed under a cancelled context must report false", ok, attempts)
	}
}

func TestDeliverHandoffAnnouncesAGivenUpSeedOnceNotPerAttempt(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "alpha.jsonl")
	if err := state.AppendTranscript(quietLog(), transcript, entries(1)[0]); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 400*time.Millisecond)
	defer cancel()
	var attempts, refusals int
	ok := DeliverHandoff(ctx, quietLog(), func(string, string) bool {
		attempts++
		return false
	}, func(string, string) { refusals++ }, transcript, "alpha")
	if ok || attempts < 2 {
		t.Fatalf("ok = %v attempts = %d, want a refusal after several attempts", ok, attempts)
	}
	if refusals != 1 {
		t.Fatalf("refusals announced = %d after %d attempts, want exactly one", refusals, attempts)
	}
}

func TestDeliverSeedAnnouncesOnceWhenItsAttemptsRunOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var attempts, refusals int
		ok := DeliverSeed(context.Background(), func(string, string) bool {
			attempts++
			return false
		}, func(string, string) { refusals++ }, "alpha", "tâche")
		if ok || attempts != 20 {
			t.Fatalf("ok = %v attempts = %d, want every one of the 20 attempts to fail", ok, attempts)
		}
		if refusals != 1 {
			t.Fatalf("refusals announced = %d after the attempts ran out, want exactly one", refusals)
		}
	})
}
