package manager

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

func createdClock() time.Time {
	return time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
}

func TestSessionCreateUnderACategoryDatesItsChannelForEachGateway(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	h.clock = createdClock
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := plain(h.sessionCreateRun(localCtx(), args("name", "demo"))); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("session not persisted")
	}
	if got := sess.GatewayOpenedAt["chat"]; got != "2026-12-26T10:00:00Z" {
		t.Fatalf("opening instant = %q, want the injected clock in RFC 3339 UTC", got)
	}
}

func TestSessionCreateWithAdoptedChannelDatesNothing(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	h.clock = createdClock
	if _, err := plain(h.sessionCreateRun(localCtx(), args("name", "guest", "channel-id", "99"))); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("guest")
	if !ok {
		t.Fatal("session not persisted")
	}
	if at, dated := sess.GatewayOpenedAt["chat"]; dated {
		t.Fatalf("adopted channel carries opening instant %q, want none", at)
	}
}

func TestSessionCreateListsItsMainChannelAsAFollow(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := plain(h.sessionCreateRun(localCtx(), args("name", "demo"))); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, _ := st.FindSession("demo")
	if len(sess.Gateways) != 1 || sess.Gateways[0] != "chat" || sess.PinnedChannel("chat") != "new-inst__demo" {
		t.Fatalf("gateways = %v at %q, want chat at the main channel", sess.Gateways, sess.PinnedChannel("chat"))
	}
}

func TestTerminalOnlySessionFollowsNothing(t *testing.T) {
	h, d, _, _, _, st := newTestHandler(t, "terminal")
	if err := st.SetHome(home.Ref{ID: "term-home", Type: "terminal"}); err != nil {
		t.Fatal(err)
	}
	h.homes = homesOf(home.Needs{Home: d, Terminal: &fakeChannelAdmin{channelKind: "terminal", idPrefix: "terminal/"}})
	if _, err := plain(h.sessionCreateRun(localCtx(), args("name", "alpha", "terminal-only", "true", "shared", "true"))); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if len(sess.Gateways) != 0 {
		t.Fatalf("terminal session follows = %v, want none", sess.Gateways)
	}
}
