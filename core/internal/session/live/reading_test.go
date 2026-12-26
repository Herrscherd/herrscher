package live

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
)

var errRefused = errors.New("refused")

type savedCursors struct {
	refuse error

	mu sync.Mutex
	at string
}

func (c *savedCursors) ReadCursor(string, string, string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at, c.at != ""
}

func (*savedCursors) SettledReads(string, string, string) []string { return nil }

func (c *savedCursors) SetReadCursor(_, _, _, cursor string, _ ...string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.refuse != nil {
		return false, c.refuse
	}
	c.at = cursor
	return true, nil
}

func (c *savedCursors) reached() string {
	at, _ := c.ReadCursor("", "", "")
	return at
}

func relaying(child string, relayed bool, err error) func(*Needs) {
	return func(needs *Needs) {
		needs.Relay = func(context.Context, contracts.Inbound) (string, bool, error) { return child, relayed, err }
	}
}

func TestAMessageTakenByAnotherSessionIsSettledAndAcknowledged(t *testing.T) {
	fx := newFixture("lead", relaying("worker", true, nil))
	read := new(readledger.Ledger).Read("m1")
	if err := fx.take(t.Context(), contracts.Inbound{Text: "@worker relis"}, read); err != nil {
		t.Fatalf("a relayed message stopped the reading: %v", err)
	}
	if !read.Settled() {
		t.Fatal("a relayed message is left to be read again")
	}
	if got := fx.queued(); len(got) != 0 {
		t.Fatalf("the session kept %v, want the message left to worker", got)
	}
	if said := fx.shown(eventwire.EventStatus); len(said) != 1 || !strings.Contains(said[0], "worker") {
		t.Fatalf("the session said %v, want one line that names worker", said)
	}
}

func TestAMessageThatCannotBeRelayedIsRefusedWithoutFallback(t *testing.T) {
	fx := newFixture("lead", relaying("", false, errRefused))
	read := new(readledger.Ledger).Read("m1")
	if err := fx.take(t.Context(), contracts.Inbound{Text: "@worker relis"}, read); err != nil {
		t.Fatalf("a refused message stopped the reading: %v", err)
	}
	if !read.Settled() || len(fx.queued()) != 0 {
		t.Fatalf("settled %t, queued %v, want the refused message settled and given to nobody", read.Settled(), fx.queued())
	}
	if said := fx.shown(eventwire.EventStatus); !slices.Equal(said, []string{errRefused.Error()}) {
		t.Fatalf("the session said %v, want the refusal", said)
	}
}

func TestAMessageThatNamesNobodyStaysWithTheSession(t *testing.T) {
	fx := newFixture("lead", relaying("", false, nil))
	read := new(readledger.Ledger).Read("m1")
	if err := fx.take(t.Context(), contracts.Inbound{Text: "@reviewer relis"}, read); err != nil {
		t.Fatal(err)
	}
	if got := fx.queued(); !slices.Equal(got, []string{"@reviewer relis"}) {
		t.Fatalf("the session kept %v, want the message whole", got)
	}
	if read.Settled() {
		t.Fatal("a message is settled before a turn takes it")
	}
}

func TestAMessageRefusedByAStoppingSessionIsNeitherAbandonedNorSettled(t *testing.T) {
	fx := newFixture("alpha", plain)
	fx.Backlog.Close(t.Context())
	read := new(readledger.Ledger).Read("m6")
	if err := fx.take(t.Context(), contracts.Inbound{Text: "m6"}, read); !errors.Is(err, turnqueue.ErrClosed) {
		t.Fatalf("take = %v, want the reading of the salon stopped", err)
	}
	if read.Settled() {
		t.Fatal("a refused message was settled, want it read again at the restart")
	}
	if got := fx.shown(eventwire.EventAbandoned); len(got) != 0 {
		t.Fatalf("a message refused while stopping was announced abandoned: %v", got)
	}
}

func TestAPlaceInASalonThatCannotBeKeptIsWarned(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader := &salonReader{batches: [][]contracts.Message{{human("m7", "ancien")}}}
		fx := newFixture("alpha", func(needs *Needs) {
			needs.Following = readIn(&screen{kind: banyan}, "S1", reader)
			needs.Cursors = &savedCursors{refuse: errRefused}
		})
		fx.start(t)
		if got := fx.warnings(); !slices.Contains(got, clitext.WarnSessionReadCursor) {
			t.Fatalf("warnings = %v, want the refused cursor", got)
		}
	})
}
