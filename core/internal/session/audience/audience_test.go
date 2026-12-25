package audience

import (
	"maps"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func kindsOf(rooms []Room) []string {
	kinds := make([]string, 0, len(rooms))
	for _, room := range rooms {
		kinds = append(kinds, room.Kind())
	}
	return kinds
}

func TestAGatewayAtAgreementsHearsOnlyWhatNeedsTheOperator(t *testing.T) {
	audience := New("", Following{
		Gateways: []contracts.GatewaySet{setOf("chat"), setOf("relay")},
		Levels:   map[string]string{"chat": LevelAgreements, "relay": LevelAll},
	})
	for name, tt := range map[string]struct {
		class Class
		want  []string
	}{
		"the course of a turn":  {ClassOf(contracts.Event{T: eventwire.EventChunk}), []string{"relay"}},
		"a half written reply":  {ClassOf(contracts.Event{T: eventwire.EventReply}), []string{"relay"}},
		"the final reply":       {ClassOf(contracts.Event{T: eventwire.EventReply, Done: true}), []string{"chat", "relay"}},
		"a question to approve": {Agreement, []string{"chat", "relay"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := kindsOf(audience.Rooms(tt.class)); !slices.Equal(got, tt.want) {
				t.Fatalf("heard by %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAPlaceStaysWithItsGatewayWhenOthersLeaveAndComeBack(t *testing.T) {
	audience := New("", Following{Gateways: []contracts.GatewaySet{setOf("a"), setOf("b"), setOf("b")}})
	audience.Bind(Following{Gateways: []contracts.GatewaySet{setOf("b"), setOf("c")}})
	audience.Bind(Following{Gateways: []contracts.GatewaySet{setOf("c"), setOf("b"), setOf("b"), setOf("a")}})

	var places []int
	for _, room := range audience.Rooms(Agreement) {
		places = append(places, room.Place)
	}
	if want := []int{3, 1, 2, 0}; !slices.Equal(places, want) {
		t.Fatalf("places of c, b, b and a = %v, want %v", places, want)
	}
}

func TestAFollowerWithoutAGatewayTakesNoPlaceAndNeverSpeaks(t *testing.T) {
	audience := New("", Following{Gateways: []contracts.GatewaySet{{Reader: &homeReader{home: "HOME"}}, setOf("chat")}})
	rooms := audience.Rooms(Agreement)
	if rooms[0].Place != noPlace || rooms[1].Place != 0 {
		t.Fatalf("places = %d and %d, want none then the first one", rooms[0].Place, rooms[1].Place)
	}
	if first, ok := audience.First(); !ok || first.Kind() != "chat" {
		t.Fatalf("first follower = %q (%v), want the one with a gateway", first.Kind(), ok)
	}
}

func TestNoFollowerIsFirstWhenNobodyFollows(t *testing.T) {
	if _, ok := New("", Following{}).First(); ok {
		t.Fatal("a session nobody follows has a first follower")
	}
}

func TestAGatewayIsReleasedFromTheMomentItLeavesUntilItFollowsAgain(t *testing.T) {
	audience := New("", Following{Gateways: []contracts.GatewaySet{setOf("chat")}})
	if audience.Released("chat") || audience.Released("relay") || !audience.Follows("chat") {
		t.Fatal("a gateway is released before it ever left")
	}
	audience.Bind(Following{})
	if !audience.Released("chat") || audience.Follows("chat") {
		t.Fatal("a gateway that left is not released")
	}
	audience.Bind(Following{Gateways: []contracts.GatewaySet{setOf("chat")}})
	if audience.Released("chat") || !audience.Follows("chat") {
		t.Fatal("a gateway that follows again is still released")
	}
}

func TestASessionIsShownInTheSalonThenTheSharedChannelThenTheHomeOfTheGateway(t *testing.T) {
	set := readingSet("chat", &homeReader{home: "HOME"})
	for name, tt := range map[string]struct {
		shared string
		salons map[string]string
		set    contracts.GatewaySet
		want   string
	}{
		"its salon":            {"C0", map[string]string{"chat": "S1"}, set, "S1"},
		"the shared channel":   {"C0", map[string]string{"relay": "S1"}, set, "C0"},
		"its home":             {"", nil, set, "HOME"},
		"nowhere it can name":  {"", nil, setOf("chat"), ""},
		"the shared by itself": {"C0", nil, setOf("chat"), "C0"},
	} {
		t.Run(name, func(t *testing.T) {
			audience := New(tt.shared, Following{Gateways: []contracts.GatewaySet{tt.set}, Salons: tt.salons})
			if got := audience.Conversation(onlyRoom(audience)); got != (contracts.Conversation{Gateway: "chat", ID: tt.want}) {
				t.Fatalf("shown in %+v, want channel %q of chat", got, tt.want)
			}
		})
	}
}

func TestAFeedSharedByTwoGatewaysIsReadOnce(t *testing.T) {
	shared, own := &homeReader{home: "HOME"}, &homeReader{home: "OWN"}
	audience := New("", Following{
		Gateways: []contracts.GatewaySet{readingSet("a", shared), readingSet("b", shared), readingSet("c", own), setOf("mute")},
		Salons:   map[string]string{"c": "S1"},
	})
	want := []Source{
		{Kind: "a", Feed: Feed{Reader: shared, Channel: "HOME"}},
		{Kind: "c", Feed: Feed{Reader: own, Channel: "S1", Pinned: true}},
	}
	if got := audience.Sources(); !slices.Equal(got, want) {
		t.Fatalf("sources = %+v, want %+v", got, want)
	}
}

func TestTheSharedChannelIsAPinnedFeed(t *testing.T) {
	audience := New("C0", Following{Gateways: []contracts.GatewaySet{readingSet("chat", &homeReader{home: "HOME"})}})
	if got := audience.Sources()[0]; got.Channel != "C0" || !got.Pinned {
		t.Fatalf("source = %+v, want the shared channel pinned", got)
	}
}

func TestAttachmentHostsAreThoseTheFollowersDeclareInLowerCase(t *testing.T) {
	declaring := func(hosts ...string) contracts.GatewaySet {
		return contracts.GatewaySet{Gateway: &postingGateway{hosts: hosts}}
	}
	for name, tt := range map[string]struct {
		sets []contracts.GatewaySet
		want map[string]bool
	}{
		"several declared":     {[]contracts.GatewaySet{declaring("cdn.example.test", "media.example.test"), declaring()}, map[string]bool{"cdn.example.test": true, "media.example.test": true}},
		"none declared":        {[]contracts.GatewaySet{declaring()}, map[string]bool{}},
		"written loosely":      {[]contracts.GatewaySet{declaring("  CDN.Example.Test  ", "", "   ")}, map[string]bool{"cdn.example.test": true}},
		"an entry without one": {[]contracts.GatewaySet{{Reader: &homeReader{}}, declaring("cdn.example.test")}, map[string]bool{"cdn.example.test": true}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := New("", Following{Gateways: tt.sets}).AttachmentHosts(); !maps.Equal(got, tt.want) {
				t.Fatalf("attachment hosts = %v, want %v", got, tt.want)
			}
		})
	}
}
