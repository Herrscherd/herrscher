package manager

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

var createdClock = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

func TestSessionCreateUnderACategoryDatesItsChannelForEachGateway(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	h.clock = func() time.Time { return createdClock }
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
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
	h.clock = func() time.Time { return createdClock }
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
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := plain(h.sessionCreateRun(localCtx(), args("name", "demo"))); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, _ := st.FindSession("demo")
	follows := followsOf(sess)
	if len(follows) != 1 || follows[0].Gateway != "chat" || follows[0].Place != "new-inst__demo" {
		t.Fatalf("follows = %+v, want chat at the main channel", follows)
	}
}

func TestTerminalOnlySessionFollowsNothing(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "terminal")
	if err := st.SetHome(state.HomeRef{ID: "term-home", Type: "terminal"}); err != nil {
		t.Fatal(err)
	}
	h.SetTerminalAdmin(&fakeChannelAdmin{channelKind: "terminal", idPrefix: "terminal/"})
	if _, err := plain(h.sessionCreateRun(localCtx(), args("name", "alpha", "terminal-only", "true", "shared", "true"))); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if got := followsOf(sess); got != nil {
		t.Fatalf("terminal session follows = %+v, want none", got)
	}
}
