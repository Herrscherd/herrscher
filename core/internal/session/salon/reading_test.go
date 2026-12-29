package salon

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

const oneRead = pollInterval / 2

var errStopping = errors.New("the session stops")

func TestEachSalonResumesFromItsOwnCursor(t *testing.T) {
	first, second := newReader(), newReader()
	s := newSession(pinned(banyan, "S1", first), pinned(cypress, "S2", second))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	s.cursors.saved[place{cypress, "S2"}] = "m9"
	listen(t, s, oneRead, func(t *testing.T, _ *Listener) {
		t.Helper()
		if got := first.read(); !slices.Equal(got, []readCall{{channel: "S1", after: "m5"}}) {
			t.Fatalf("S1 read %v, want one read after m5", got)
		}
		if got := second.read(); !slices.Equal(got, []readCall{{channel: "S2", after: "m9"}}) {
			t.Fatalf("S2 read %v, want one read after m9", got)
		}
	})
}

func TestAFirstFollowStartsAfterTheLatestMessage(t *testing.T) {
	reader := newReader([]gateway.Message{human("m7")})
	s := newSession(pinned(banyan, "S1", reader))
	listen(t, s, oneRead, func(t *testing.T, _ *Listener) {
		t.Helper()
		if got := reader.read(); len(got) != 2 || got[0].after != "" || got[1].after != "m7" {
			t.Fatalf("reads = %v, want the latest message, then what follows m7", got)
		}
		if got := s.texts(); len(got) != 0 {
			t.Fatalf("a first follow replayed %v, want nothing", got)
		}
		if got, _ := s.cursors.Saved(banyan, "S1"); got != "m7" {
			t.Fatalf("saved cursor = %q, want m7 kept for the next restart", got)
		}
	})
}

func TestAFirstFollowWaitsForTheSalonRatherThanReplayingIt(t *testing.T) {
	reader := newReader([]gateway.Message{human("m7")})
	reader.failures = 3
	s := newSession(pinned(banyan, "S1", reader))
	listen(t, s, 7*time.Second+oneRead, func(t *testing.T, _ *Listener) {
		t.Helper()
		want := []time.Duration{0, time.Second, 3 * time.Second, 7 * time.Second, 7 * time.Second}
		if got := reader.times(); !slices.Equal(got, want) {
			t.Fatalf("read at %v, want %v", got, want)
		}
		if got := s.texts(); len(got) != 0 {
			t.Fatalf("the salon was replayed: %v", got)
		}
	})
}

func TestASharedSalonIsReadFromItsStartWithoutACursor(t *testing.T) {
	reader := newReader([]gateway.Message{human("m1")})
	s := newSession(audience.Source{Kind: banyan, Feed: audience.Feed{Reader: reader, Channel: "HOME"}})
	listen(t, s, oneRead, func(t *testing.T, _ *Listener) {
		t.Helper()
		s.reads[0].Settle()
		if got := s.texts(); !slices.Equal(got, []string{"m1"}) {
			t.Fatalf("taken = %v, want m1", got)
		}
		if len(s.cursors.saved) != 0 {
			t.Fatalf("a salon the session did not choose saved %v", s.cursors.saved)
		}
	})
}

func TestAMessageIsTakenWithItsAuthorAndItsSalon(t *testing.T) {
	message := human("m6")
	message.Attachments = []contracts.Attachment{{Filename: "plan.png"}}
	s := newSession(pinned(banyan, "S1", newReader([]gateway.Message{message})))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	listen(t, s, oneRead, func(t *testing.T, _ *Listener) {
		t.Helper()
		if len(s.taken) != 1 {
			t.Fatalf("taken = %v, want one message", s.taken)
		}
		got := s.taken[0]
		if got.Author != "Shan" || got.AuthorID != "u1" || got.MessageID != "m6" || got.Conversation != (contracts.Conversation{Gateway: banyan, ID: "S1"}) || len(got.Attachments) != 1 {
			t.Fatalf("taken = %+v, want the author, the salon and the file of the message", got)
		}
	})
}

func TestTheCursorWaitsForTheMessageToSettle(t *testing.T) {
	s := newSession(pinned(banyan, "S1", newReader([]gateway.Message{human("m6")})))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	listen(t, s, oneRead, func(t *testing.T, _ *Listener) {
		t.Helper()
		if got, _ := s.cursors.Saved(banyan, "S1"); got != "m5" {
			t.Fatalf("cursor = %q while m6 waits, want m5", got)
		}
		s.reads[0].Settle()
		if got, _ := s.cursors.Saved(banyan, "S1"); got != "m6" {
			t.Fatalf("cursor = %q once m6 settled, want m6", got)
		}
	})
}

func TestAMessageAlreadySettledOrHeldIsNotTakenAgain(t *testing.T) {
	s := newSession(pinned(banyan, "S1", newReader([]gateway.Message{human("m6"), human("m7"), human("m8")})))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	s.cursors.settled[place{banyan, "S1"}] = []string{"m7"}
	s.held = []string{"m6"}
	listen(t, s, oneRead, func(t *testing.T, _ *Listener) {
		t.Helper()
		if got := s.texts(); !slices.Equal(got, []string{"m8"}) {
			t.Fatalf("taken = %v, want only m8", got)
		}
	})
}

func TestARefusedMessageStopsTheReadingAndStaysUnread(t *testing.T) {
	reader := newReader([]gateway.Message{human("m6"), human("m7")})
	s := newSession(pinned(banyan, "S1", reader))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	s.refuse = errStopping
	listen(t, s, time.Minute, func(t *testing.T, _ *Listener) {
		t.Helper()
		if got := reader.read(); len(got) != 1 {
			t.Fatalf("reads = %v, want the reading stopped by the refusal", got)
		}
		if got, _ := s.cursors.Saved(banyan, "S1"); got != "m5" {
			t.Fatalf("a refused message moved the cursor to %q, want m5", got)
		}
	})
}

func TestNothingIsTakenOnceTheSessionStops(t *testing.T) {
	s := newSession(pinned(banyan, "S1", newReader([]gateway.Message{human("m6"), human("m7")})))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s.onTake = cancel
		s.listener().Start(ctx)
		synctest.Wait()
		if got := s.texts(); !slices.Equal(got, []string{"m6"}) {
			t.Fatalf("taken = %v, want nothing after the stop", got)
		}
	})
}

func TestABatchOfBotsMovesTheCursorWithoutATurn(t *testing.T) {
	batch := bots(batchSize)
	batch[batchSize-1].ID = "last"
	reader := newReader(batch, []gateway.Message{human("m6")})
	s := newSession(pinned(banyan, "S1", reader))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	listen(t, s, pollInterval+oneRead, func(t *testing.T, _ *Listener) {
		t.Helper()
		if got := reader.read(); len(got) != 2 || got[1].after != "last" {
			t.Fatalf("reads = %v, want the second one after the last bot", got)
		}
		if got, _ := s.cursors.Saved(banyan, "S1"); got != "last" {
			t.Fatalf("cursor = %q, want it past the bots", got)
		}
		if got := s.texts(); !slices.Equal(got, []string{"m6"}) {
			t.Fatalf("taken = %v, want only the person", got)
		}
	})
}

func TestABacklogIsReportedOnlyWhenTheSalonIsReadFromItsStart(t *testing.T) {
	cases := []struct {
		name   string
		cursor string
		count  int
		want   []string
	}{
		{"an empty cursor and a full batch", "", batchSize, []string{"S1"}},
		{"an empty cursor and a short batch", "", batchSize - 1, nil},
		{"a cursor and a full batch", "m5", batchSize, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSession(pinned(banyan, "S1", newReader(bots(tc.count), bots(batchSize))))
			s.cursors.saved[place{banyan, "S1"}] = tc.cursor
			listen(t, s, pollInterval+oneRead, func(t *testing.T, _ *Listener) {
				t.Helper()
				if !slices.Equal(s.behind, tc.want) {
					t.Fatalf("reported %v, want %v", s.behind, tc.want)
				}
			})
		})
	}
}

func TestAFailingSalonIsReadLessAndLessOften(t *testing.T) {
	reader := newReader()
	reader.failures = 3
	s := newSession(pinned(banyan, "S1", reader))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	listen(t, s, 760*time.Millisecond, func(t *testing.T, _ *Listener) {
		t.Helper()
		want := []time.Duration{0, 100 * time.Millisecond, 300 * time.Millisecond, 700 * time.Millisecond, 750 * time.Millisecond}
		if got := reader.times(); !slices.Equal(got, want) {
			t.Fatalf("read at %v, want %v", got, want)
		}
	})
}

func TestAFailingSalonIsStillReadEveryThirtySeconds(t *testing.T) {
	reader := newReader()
	reader.failures = 1 << 20
	s := newSession(pinned(banyan, "S1", reader))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	listen(t, s, 10*time.Minute, func(t *testing.T, _ *Listener) {
		t.Helper()
		times := reader.times()
		if got := times[len(times)-1] - times[len(times)-2]; got != longestRetry {
			t.Fatalf("the last wait = %v, want %v", got, longestRetry)
		}
	})
}
