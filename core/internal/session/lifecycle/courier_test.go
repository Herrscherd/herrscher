package lifecycle

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type door struct {
	open     bool
	attempts []string
	refusals int
}

func (d *door) courier() Courier {
	return Courier{
		Seed: func(session, message string) bool {
			d.attempts = append(d.attempts, session+"|"+message)
			return d.open
		},
		Refuse: func(string, string) { d.refusals++ },
		After:  time.After,
	}
}

func TestACourierWithoutRecordedTurnsSendsNothing(t *testing.T) {
	var opened door
	if !opened.courier().Carry(t.Context(), "alpha", nil, contracts.HandoffFull) || len(opened.attempts) != 0 {
		t.Fatalf("attempts = %v, a session without turns has nothing to hand over", opened.attempts)
	}
}

func TestACourierSendsTheEarlierTurnsToTheSession(t *testing.T) {
	opened := door{open: true}
	if !opened.courier().Carry(t.Context(), "alpha", entries(2), contracts.HandoffFull) || len(opened.attempts) != 1 {
		t.Fatalf("attempts = %v, want one delivery", opened.attempts)
	}
	name, message, _ := strings.Cut(opened.attempts[0], "|")
	if name != "alpha" || !strings.Contains(message, "msgA") || !strings.Contains(message, "msgB") {
		t.Fatalf("delivered %q, want the earlier turns for alpha", opened.attempts[0])
	}
}

func TestACourierGivesUpOnceItsCallerIsGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var shut door
		taken := shut.courier().Deliver(ctx, "alpha", "tâche")
		if taken || !slices.Equal(shut.attempts, []string{"alpha|tâche"}) || shut.refusals != 1 {
			t.Fatalf("taken = %v attempts = %v refusals = %d, want one attempt and one refusal", taken, shut.attempts, shut.refusals)
		}
	})
}

func TestACourierAnnouncesAGivenUpMessageOnceNotPerAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 2*seedRetryWait+seedRetryWait/2)
		defer cancel()
		var shut door
		if shut.courier().Carry(ctx, "alpha", entries(1), contracts.HandoffFull) || len(shut.attempts) != 3 || shut.refusals != 1 {
			t.Fatalf("attempts = %d refusals = %d, want three attempts and one refusal", len(shut.attempts), shut.refusals)
		}
	})
}

func TestACourierAnnouncesOnceWhenItsAttemptsRunOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		var shut door
		if shut.courier().Deliver(t.Context(), "alpha", "tâche") || len(shut.attempts) != seedAttempts || shut.refusals != 1 {
			t.Fatalf("attempts = %d refusals = %d, want %d attempts and one refusal", len(shut.attempts), shut.refusals, seedAttempts)
		}
		if waited := time.Since(started); waited != seedAttempts*seedRetryWait {
			t.Fatalf("waited %v between the attempts, want %v", waited, seedAttempts*seedRetryWait)
		}
	})
}
