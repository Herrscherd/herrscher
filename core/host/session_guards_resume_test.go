package host

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnUnresumedSessionStaysPendingForTheNextStart(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.RecordSelfRestart("alpha", time.Now(), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	resumeAfterSelfRestart(ctx, store, func(string, string) bool { return false }, func(string) string { return "reprends" }, slog.New(slog.DiscardHandler))
	pending, err := store.TakeRestartResumes()
	if err != nil || !slices.Equal(pending, []string{"alpha"}) {
		t.Fatalf("pending after an unresumed restart = %v, err %v, want alpha kept for the next start", pending, err)
	}
}
