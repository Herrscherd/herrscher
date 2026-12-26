package manager

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTheChannelOfASessionIsShownByItsGateway(t *testing.T) {
	h, d, _, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo")); err != nil {
		t.Fatal(err)
	}
	sess, found := st.FindSession("demo")
	if !found {
		t.Fatal("session not persisted")
	}
	if got, want := h.ChannelRef(sess), d.ChannelRef("new-inst__demo"); got != want {
		t.Fatalf("channel = %q, want the gateway reference %q", got, want)
	}
}

type bareChannels struct{ *fakeChannelAdmin }

func (bareChannels) ChannelRef(channelID string) string { return channelID }

func TestTheChannelOfATerminalSessionIsShownByTheTerminal(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	h.SetTerminalAdmin(bareChannels{&fakeChannelAdmin{channelKind: "terminal", idPrefix: "terminal/"}})
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if got := h.ChannelRef(state.Session{Name: "alpha", ChannelID: "terminal/alpha-1", Type: "text"}); got != "terminal/alpha-1" {
		t.Fatalf("channel = %q, want the terminal reference", got)
	}
}
