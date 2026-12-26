package board_test

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/board"
)

func TestTheStateFollowsWhatCallsMostForAPerson(t *testing.T) {
	seenAt := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	const unread, read = "2026-01-01T10:30:00Z", "2026-01-01T09:00:00Z"
	cases := []struct {
		name  string
		facts board.Facts
		want  board.State
	}{
		{"waiting beats everything", board.Facts{Waiting: true, Working: true, Archived: true, Complete: true, LastDone: unread}, board.Waiting},
		{"working beats archived", board.Facts{Working: true, Archived: true, Complete: true, LastDone: unread}, board.Working},
		{"archived when quiet", board.Facts{Archived: true, Complete: true, LastDone: unread}, board.Archived},
		{"unread finished answer is review", board.Facts{Complete: true, LastDone: unread}, board.Review},
		{"read answer is idle", board.Facts{Complete: true, LastDone: read}, board.Idle},
		{"no answer yet is idle", board.Facts{Complete: true}, board.Idle},
		{"unreadable transcript is unknown, not idle", board.Facts{}, board.Unknown},
		{"unreadable transcript never reads as review", board.Facts{LastDone: unread}, board.Unknown},
		{"waiting still beats an unreadable transcript", board.Facts{Waiting: true}, board.Waiting},
		{"working still beats an unreadable transcript", board.Facts{Working: true}, board.Working},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.facts.SeenAt = seenAt
			if got := board.StateOf(tc.facts); got != tc.want {
				t.Fatalf("StateOf = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAFinishedAnswerNeedsReviewUntilAPersonLooks(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	seen := board.NewSeen(func() time.Time { return now })
	stateOf := func(done string) board.State {
		return board.StateOf(board.Facts{Complete: true, LastDone: done, SeenAt: seen.Since("alpha")})
	}
	if got := stateOf("2026-01-01T09:00:00Z"); got != board.Idle {
		t.Fatalf("state = %q, want %q: an answer from before the start is not new", got, board.Idle)
	}
	const done = "2026-01-01T10:30:00Z"
	if got := stateOf(done); got != board.Review {
		t.Fatalf("state = %q, want %q for an answer finished after the start", got, board.Review)
	}
	now = now.Add(31 * time.Minute)
	seen.Mark("beta")
	if got := stateOf(done); got != board.Review {
		t.Fatalf("state = %q, want %q: looking at another session reads nothing here", got, board.Review)
	}
	seen.Mark("alpha")
	if got := stateOf(done); got != board.Idle {
		t.Fatalf("state = %q, want %q once a person has looked", got, board.Idle)
	}
}
