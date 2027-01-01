package home_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

func cutWorld(cut string) (*home.Desk, *fakeAdmin, *fakeAdmin) {
	chat := &fakeAdmin{name: "chat", kinds: containers()}
	wireless := &fakeAdmin{name: "wireless", kinds: containers()}
	desk := home.New(home.Needs{
		Messages: clitext.NewMessages(),
		Home:     chat,
		HomeKind: "chat",
		Terminal: &fakeAdmin{name: "screen"},
		Gateways: map[string]home.Admin{"chat": chat, "wireless": wireless},
		Cut:      func(kind string) bool { return kind == cut },
	})
	return desk, chat, wireless
}

func TestAHomeOnACutGatewayOpensASessionWithoutAChannel(t *testing.T) {
	desk, chat, _ := cutWorld("chat")
	place, err := desk.Choose(t.Context(), home.Wish{Current: currentHome()})
	if err != nil {
		t.Fatal(err)
	}
	if place.ServedByChat() || place.Announced() {
		t.Fatal("a home on a switched-off gateway is still served by chat or announced")
	}
	opened, err := desk.Open(t.Context(), place, "title", i18n.English)
	if err != nil {
		t.Fatalf("opening under a cut home: %v", err)
	}
	if opened.Channel != "" || opened.Owned {
		t.Fatalf("opened %+v, want no channel", opened)
	}
	if len(chat.opened) != 0 || len(chat.posted) != 0 {
		t.Fatalf("the cut gateway received %v and %v, want nothing", chat.opened, chat.posted)
	}
}

func TestAHomeUnderACutGatewayIsRefusedAndNothingIsOpened(t *testing.T) {
	desk, chat, _ := cutWorld("chat")
	_, err := desk.Choose(t.Context(), home.Wish{Current: currentHome(), Under: "a-forum"})
	if cut, found := errors.AsType[*home.GatewayCutError](err); !found || cut.Gateway != "chat" {
		t.Fatalf("choosing a home under a cut gateway = %v, want a refusal naming chat", err)
	}
	if len(chat.opened) != 0 || len(chat.posted) != 0 {
		t.Fatal("a conversation was created on a switched-off gateway")
	}
}

func TestAnAdoptedConversationOfACutGatewayIsRefused(t *testing.T) {
	desk, _, _ := cutWorld("wireless")
	place, err := desk.Choose(t.Context(), home.Wish{Current: currentHome(), Adopted: "42"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = desk.AnnouncedBy(place, []string{"wireless"})
	if cut, found := errors.AsType[*home.GatewayCutError](err); !found || cut.Gateway != "wireless" {
		t.Fatalf("adopting a conversation of a cut gateway = %v, want a refusal naming wireless", err)
	}
}

func TestASalonOfACutGatewayIsNotOpened(t *testing.T) {
	desk, _, wireless := cutWorld("wireless")
	_, err := desk.OpenSalon(t.Context(), "wireless", "a-category", "title", i18n.English)
	if cut, found := errors.AsType[*home.GatewayCutError](err); !found || cut.Gateway != "wireless" {
		t.Fatalf("opening a salon on a cut gateway = %v, want a refusal naming wireless", err)
	}
	if len(wireless.opened) != 0 {
		t.Fatal("a salon was created on a switched-off gateway")
	}
}
