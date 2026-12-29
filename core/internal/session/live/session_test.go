package live

import (
	"slices"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

func TestAMessageOfASalonGoesToTheAgentAndItsReplyToTheFollowers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader := &salonReader{batches: [][]gateway.Message{{human("m2", "bonjour")}}}
		cursors := &savedCursors{at: "m1"}
		fx := newFixture("alpha", func(needs *Needs) {
			needs.Following = readIn(&screen{kind: banyan}, "S1", reader)
			needs.Cursors = cursors
		})
		followers := &screen{kind: banyan}
		fx.Bind(readIn(followers, "S1", reader))
		fx.start(t)
		fx.hears(t, "bonjour")
		fx.says <- contracts.Event{Body: contracts.ReplyEvent{Text: "salut"}}
		synctest.Wait()
		if got := followers.texts(contracts.EventReply); !slices.Equal(got, []string{"salut"}) {
			t.Fatalf("the followers saw the replies %v, want salut", got)
		}
		if got := cursors.reached(); got != "m2" {
			t.Fatalf("the salon would be read again after %q, want after m2", got)
		}
	})
}

func TestASalonFollowedWhileTheSessionRunsIsRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture("alpha", func(needs *Needs) { needs.Cursors = &savedCursors{at: "m1"} })
		fx.start(t)
		reader := &salonReader{batches: [][]gateway.Message{{human("m2", "bonjour")}}}
		fx.Bind(readIn(&screen{kind: cypress}, "S2", reader))
		synctest.Wait()
		if after, read := reader.firstRead(); !read || after != "m1" {
			t.Fatalf("the salon was read %t after %q, want it read after m1", read, after)
		}
		fx.hears(t, "bonjour")
	})
}

func TestTheFollowersOfAMomentAloneReceiveWhatTheSessionSays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture("alpha", plain)
		fx.start(t)
		next := &screen{kind: cypress}
		fx.Bind(audience.Following{Gateways: []plugin.GatewaySet{{Gateway: next}}})
		fx.Voice.Say(t.Context(), contracts.Event{Body: contracts.StatusTextEvent{Text: "prêt"}})
		synctest.Wait()
		if got := next.texts(contracts.EventStatus); !slices.Equal(got, []string{"prêt"}) {
			t.Fatalf("the new follower saw %v, want prêt", got)
		}
		if got := fx.screen.texts(contracts.EventStatus); len(got) != 0 {
			t.Fatalf("the former follower saw %v, want nothing", got)
		}
	})
}

func TestASessionWithoutSignInsNorCursorsRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader := &salonReader{batches: [][]gateway.Message{{human("m1", "ancien")}, {human("m2", "bonjour")}}}
		fx := newFixture("alpha", func(needs *Needs) { needs.Following = readIn(&screen{kind: banyan}, "S1", reader) })
		fx.start(t)
		fx.hears(t, "bonjour")
	})
}
