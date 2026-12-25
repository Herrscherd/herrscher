package salon

import (
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestASalonChangeMovesTheReading(t *testing.T) {
	former, latter := newReader(), newReader()
	s := newSession(pinned(banyan, "S1", former))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	s.cursors.saved[place{banyan, "S2"}] = "m9"
	listen(t, s, oneRead, func(t *testing.T, listener *Listener) {
		t.Helper()
		s.sources[0] = pinned(banyan, "S2", latter)
		listener.Reconcile()
		time.Sleep(time.Second)
		synctest.Wait()
		if got := former.read(); len(got) != 1 {
			t.Fatalf("the former salon was read %d times, want its reading stopped", len(got))
		}
		if got := latter.read(); len(got) < 2 || got[0].channel != "S2" || got[0].after != "m9" {
			t.Fatalf("reads = %v, want S2 read from its own cursor", got)
		}
	})
}

func TestAnUnchangedSalonKeepsItsReading(t *testing.T) {
	reader := newReader()
	s := newSession(pinned(banyan, "S1", reader))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	listen(t, s, oneRead, func(t *testing.T, listener *Listener) {
		t.Helper()
		listener.Reconcile()
		listener.Start(t.Context())
		synctest.Wait()
		if got := reader.read(); len(got) != 1 {
			t.Fatalf("reads = %v, want the salon still read once", got)
		}
	})
}

func TestAClosedSalonNoLongerMovesItsCursor(t *testing.T) {
	s := newSession(pinned(banyan, "S1", newReader([]contracts.Message{human("m6")})))
	s.cursors.saved[place{banyan, "S1"}] = "m5"
	listen(t, s, oneRead, func(t *testing.T, listener *Listener) {
		t.Helper()
		s.sources = nil
		listener.Reconcile()
		s.reads[0].Settle()
		if got, _ := s.cursors.Saved(banyan, "S1"); got != "m5" {
			t.Fatalf("a closed salon moved the cursor to %q, want m5", got)
		}
	})
}

func TestNothingIsReadBeforeTheStart(t *testing.T) {
	reader := newReader()
	s := newSession(pinned(banyan, "S1", reader))
	synctest.Test(t, func(t *testing.T) {
		s.listener().Reconcile()
		synctest.Wait()
		if got := reader.read(); len(got) != 0 {
			t.Fatalf("reads = %v, want none before the start", got)
		}
	})
}
