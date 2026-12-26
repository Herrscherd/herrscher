package manager

import (
	"context"
	"strconv"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestArchiveKeepsCloseRemovesTranscript(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatal(err)
	}
	tp := transcripts.Path(h.PartDir(), "keep")
	if err := transcripts.Append(quietLog(), tp, transcripts.Entry{Ts: "t", Role: "user", Text: "hi"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionArchiveRun(context.Background(), args("name", "keep")); err != nil {
		t.Fatalf("archive: %v", err)
	}
	sess, ok := st.FindSession("keep")
	if !ok {
		t.Fatalf("archive must keep the row")
	}
	if !sess.Archived {
		t.Fatalf("archive must set Archived")
	}
	if got := transcripts.Read(quietLog(), tp, 0); len(got) != 1 {
		t.Fatalf("archive must keep the transcript, got %d entries", len(got))
	}
	if len(sup.stopped) == 0 {
		t.Fatalf("archive must stop the supervised child")
	}

	if _, err := h.sessionCloseRun(context.Background(), args("name", "keep")); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, ok := st.FindSession("keep"); ok {
		t.Fatalf("close must remove the row")
	}
	if got := transcripts.Read(quietLog(), tp, 0); got != nil {
		t.Fatalf("close must purge the transcript, got %v", got)
	}
}

func TestArchiveNoticeCountsTheKeptTurns(t *testing.T) {
	cases := []struct {
		kept int
		want string
	}{
		{kept: 1, want: "1 kept turn will be resent when the session is unarchived"},
		{kept: 2, want: "2 kept turns will be resent when the session is unarchived"},
	}
	for _, tc := range cases {
		text := archiveTextWithKeptTurns(t, tc.kept)
		if !strings.Contains(text, tc.want) {
			t.Fatalf("archive with %d kept turns = %q, want the notice %q", tc.kept, text, tc.want)
		}
	}
}

func archiveTextWithKeptTurns(t *testing.T, kept int) string {
	t.Helper()
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatal(err)
	}
	for index := range kept {
		turn := parkedturns.Turn{ID: strconv.Itoa(index), Event: contracts.Event{T: eventwire.EventInput, Text: "kept"}}
		if _, err := st.AddParkedTurn("keep", turn, 8); err != nil {
			t.Fatal(err)
		}
	}
	res, err := h.sessionArchiveRun(context.Background(), args("name", "keep"))
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	text, ok := res.Data().(string)
	if !ok {
		t.Fatalf("archive returned %T, want a string", res.Data())
	}
	return text
}
