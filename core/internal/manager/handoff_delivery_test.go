package manager

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestDeliverHandoffWithoutRecordedTurnsSendsNothing(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "none.jsonl")
	seeded := false
	ok := DeliverHandoff(t.Context(), quietLog(), func(string, string) bool {
		seeded = true
		return true
	}, transcript, "alpha")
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
	}, transcript, "alpha")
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
	}, transcript, "alpha")
	if ok || !slices.Equal(attempts, []string{"alpha"}) {
		t.Fatalf("ok = %v attempts = %v, a refused seed under a cancelled context must report false", ok, attempts)
	}
}
