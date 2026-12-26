package manager

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

func TestTheChannelOfASessionIsShownByItsGateway(t *testing.T) {
	h, d, _, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo")); err != nil {
		t.Fatal(err)
	}
	sess, found := st.FindSession("demo")
	if !found {
		t.Fatal("session not persisted")
	}
	if got, want := h.homes.Shown(sess.Conversation()), d.ChannelRef("new-inst__demo"); got != want {
		t.Fatalf("channel = %q, want the gateway reference %q", got, want)
	}
}
