package host

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type overviewExpiringContext struct {
	context.Context
	checks int
}

func (c *overviewExpiringContext) Err() error {
	if c.checks <= 0 {
		return context.Canceled
	}
	c.checks--
	return nil
}

func writeOverviewTranscript(t *testing.T, lines int) string {
	t.Helper()
	var b strings.Builder
	for i := range lines {
		fmt.Fprintf(&b, "{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":\"user\",\"text\":\"ligne %d\"}\n", i)
	}
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeOverviewReplies(t *testing.T, path string, lines int) {
	t.Helper()
	var b strings.Builder
	for i := range lines {
		fmt.Fprintf(&b, "{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":\"assistant\",\"text\":\"reponse %d\"}\n", i)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestOverviewTallyIsZeroWhenItsBudgetEndsMidRead(t *testing.T) {
	const lines = 1000
	path := writeOverviewTranscript(t, lines)
	cache := transcripts.NewCache(slog.New(slog.DiscardHandler))
	got, complete := transcriptTally(t.Context(), cache, path)
	if !complete || got.Entries != lines {
		t.Fatalf("transcriptTally with a live context: Entries = %d, complete = %t, want %d and true", got.Entries, complete, lines)
	}
	cold := transcripts.NewCache(slog.New(slog.DiscardHandler))
	got, complete = transcriptTally(&overviewExpiringContext{Context: t.Context(), checks: 2}, cold, path)
	if complete || got != (transcripts.Tally{}) {
		t.Fatalf("transcriptTally with the budget ending mid-read: Entries = %d, complete = %t, want the zero Tally and false so no partial cost or state is shown", got.Entries, complete)
	}
}

func TestOverviewIsUnknownAndFlaggedWhenAReviewCannotBeReadWithinItsBudget(t *testing.T) {
	const lines = 1000
	partDir := t.TempDir()
	writeOverviewReplies(t, state.TranscriptPath(partDir, "lead"), lines)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Name: "lead", Worktree: "/wt/lead"}, nil); err != nil {
		t.Fatal(err)
	}
	newSource := func() overviewSource {
		return overviewSource{
			st:        st,
			branches:  &fakeWTC{},
			partDir:   partDir,
			sessions:  newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil),
			approvals: newApprovalTable(io.Discard),
			folds:     transcripts.NewCache(discardLogger()),
			seen:      newSeenTable(time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)),
		}
	}

	live := newSource().overviews(t.Context())
	if len(live) != 1 || live[0].State != overviewReview || live[0].Incomplete || live[0].Cost == nil {
		t.Fatalf("overview with a live context = %+v, want one review row, complete", live)
	}

	cold := newSource().overviews(&overviewExpiringContext{Context: t.Context(), checks: 2})
	if len(cold) != 1 || cold[0].State != overviewUnknown || !cold[0].Incomplete {
		t.Fatalf("overview with the budget ending mid-read = %+v, want one unknown row flagged incomplete", cold)
	}
	if cold[0].Cost != nil || cold[0].LastTs != "" || cold[0].LastDoneTs != "" {
		t.Fatalf("incomplete overview row carries transcript fields: %+v", cold[0])
	}
}
