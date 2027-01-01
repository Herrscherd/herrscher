package audience

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestASwitchedOffGatewayHearsAndSpeaksNothing(t *testing.T) {
	off := map[string]bool{"chat": true}
	audience := New("", Following{
		Gateways: []plugin.GatewaySet{readingSet("chat", &homeReader{home: "HOME"}), setOf("relay")},
		Enabled:  func(kind string) bool { return !off[kind] },
	})
	if got := kindsOf(audience.Rooms(Agreement)); !slices.Equal(got, []string{"relay"}) {
		t.Fatalf("heard by %v, want only relay", got)
	}
	if audience.Follows("chat") || audience.Open("chat") {
		t.Fatal("a switched-off gateway still follows the session")
	}
	if room, ok := audience.First(); !ok || room.Kind() != "relay" {
		t.Fatalf("first follower = %q, want relay", room.Kind())
	}
	if sources := audience.Sources(); len(sources) != 0 {
		t.Fatalf("salons read = %+v, want the switched-off chat salon left out", sources)
	}
}

func TestTheSwitchIsReadAtUseSoAGatewayComesBackWithoutRebinding(t *testing.T) {
	var off bool
	audience := New("", Following{
		Gateways: []plugin.GatewaySet{setOf("chat")},
		Enabled:  func(string) bool { return !off },
	})
	if !audience.Follows("chat") {
		t.Fatal("a switched-on gateway does not follow the session")
	}
	off = true
	if audience.Follows("chat") || len(audience.Rooms(Stream)) != 0 {
		t.Fatal("a gateway switched off at use still receives")
	}
	off = false
	if got := kindsOf(audience.Rooms(Stream)); !slices.Equal(got, []string{"chat"}) {
		t.Fatalf("after switching back on, heard by %v, want chat", got)
	}
}

func TestAGatewayWithoutASwitchStaysOn(t *testing.T) {
	audience := New("", Following{Gateways: []plugin.GatewaySet{setOf("chat")}})
	if !audience.Open("chat") {
		t.Fatal("a gateway with no switch is off")
	}
}

func TestEmitToASwitchedOffGatewayShowsNothing(t *testing.T) {
	var off bool
	audience := New("", Following{
		Gateways: []plugin.GatewaySet{setOf("chat")},
		Enabled:  func(string) bool { return !off },
	})
	room := onlyRoom(audience)
	off = true
	if audience.Emit(t.Context(), room, contracts.Event{Body: contracts.ReplyEvent{Text: "hi"}}) {
		t.Fatal("a reply was shown through a switched-off gateway")
	}
}

func TestAMessageWrittenWhileSwitchedOffIsNotReplayedWhenSwitchedOn(t *testing.T) {
	var off bool
	chat := &postingGateway{kind: "chat"}
	audience := New("", Following{
		Gateways: []plugin.GatewaySet{{Gateway: chat}},
		Enabled:  func(string) bool { return !off },
	})
	room := onlyRoom(audience)
	off = true
	if audience.Emit(t.Context(), room, contracts.Event{Body: contracts.ReplyEvent{Text: "lost"}}) {
		t.Fatal("a reply written during the cut was admitted")
	}
	off = false
	if !audience.Emit(t.Context(), room, contracts.Event{Body: contracts.ReplyEvent{Text: "kept"}}) {
		t.Fatal("a reply written after the switch back on was refused")
	}
	for _, text := range chat.posted {
		if strings.Contains(text, "lost") {
			t.Fatalf("the reply written during the cut was replayed: %q", chat.posted)
		}
	}
	if !slices.ContainsFunc(chat.posted, func(text string) bool { return strings.Contains(text, "kept") }) {
		t.Fatalf("the reply written after the switch back on was not posted: %q", chat.posted)
	}
}
