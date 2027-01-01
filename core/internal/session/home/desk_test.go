package home_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

var errGatewayDown = errors.New("gateway down")

type opening struct{ under, title, words string }

type fakeAdmin struct {
	name     string
	kinds    map[string]string
	opened   []opening
	posted   []opening
	archived []string
	err      error
}

func (f *fakeAdmin) Kind(_ context.Context, channelID string) (string, error) {
	return f.kinds[channelID], f.err
}

func (f *fakeAdmin) CreateUnder(_ context.Context, parentID, title string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.opened = append(f.opened, opening{under: parentID, title: title})
	return f.name + "-channel", nil
}

func (f *fakeAdmin) ForumPost(_ context.Context, forumID, title, words string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.posted = append(f.posted, opening{under: forumID, title: title, words: words})
	return f.name + "-post", nil
}

func (f *fakeAdmin) Archive(_ context.Context, channelID string) error {
	if f.err != nil {
		return f.err
	}
	f.archived = append(f.archived, channelID)
	return nil
}

func (f *fakeAdmin) ChannelRef(channelID string) string { return f.name + ":" + channelID }

func containers() map[string]string {
	return map[string]string{"a-category": home.Category, "a-forum": home.Forum, "a-text": ""}
}

type world struct {
	desk                   *home.Desk
	chat, wireless, screen *fakeAdmin
}

func newWorld() world {
	chat := &fakeAdmin{name: "chat", kinds: containers()}
	wireless := &fakeAdmin{name: "wireless", kinds: containers()}
	screen := &fakeAdmin{name: "screen"}
	desk := home.New(home.Needs{
		Messages: clitext.NewMessages(),
		Home:     chat,
		Terminal: screen,
		Gateways: map[string]home.Admin{"chat": chat, "wireless": wireless},
	})
	return world{desk: desk, chat: chat, wireless: wireless, screen: screen}
}

func deskWithoutGateway() *home.Desk {
	return home.New(home.Needs{Messages: clitext.NewMessages()})
}

func currentHome() home.Ref { return home.Ref{ID: "current", Type: home.Category} }

func TestANewSessionGoesWhereItsAuthorWants(t *testing.T) {
	cases := []struct {
		name  string
		wish  home.Wish
		where home.Ref
		shown string
	}{
		{"with nothing asked it goes to the home of the daemon", home.Wish{Current: currentHome()}, currentHome(), "chat:1"},
		{"under another home", home.Wish{Current: currentHome(), Under: "a-forum"}, home.Ref{ID: "a-forum", Type: home.Forum}, "chat:1"},
		{"in the terminal", home.Wish{Current: currentHome(), Terminal: true}, home.TerminalRef(), "screen:1"},
		{"in a conversation it adopts", home.Wish{Current: currentHome(), Adopted: "42"}, currentHome(), "chat:1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			place, err := newWorld().desk.Choose(t.Context(), tc.wish)
			if err != nil {
				t.Fatal(err)
			}
			if place.Home != tc.where || place.Adopted != tc.wish.Adopted || place.Shown("1") != tc.shown {
				t.Fatalf("place = %+v shown as %q, want %+v shown as %q", place, place.Shown("1"), tc.where, tc.shown)
			}
		})
	}
}

func TestAWishThatContradictsItselfIsRefused(t *testing.T) {
	cases := []struct {
		name string
		wish home.Wish
		want error
	}{
		{"adopting a conversation and opening one", home.Wish{Under: "a-category", Adopted: "42"}, home.ErrConflictingChannel},
		{"adopting is named before the terminal", home.Wish{Under: "a-category", Adopted: "42", Terminal: true}, home.ErrConflictingChannel},
		{"the terminal and a home", home.Wish{Under: "a-category", Terminal: true}, home.ErrConflictingPlacement},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := newWorld().desk.Choose(t.Context(), tc.wish); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAPlaceNoGatewayManagesIsRefusedOnlyWhenOneMustOpen(t *testing.T) {
	desk := deskWithoutGateway()
	for _, wish := range []home.Wish{{Terminal: true}, {Current: currentHome(), Under: "a-category"}} {
		if _, err := desk.Choose(t.Context(), wish); !errors.Is(err, home.ErrNoChannelAdmin) {
			t.Errorf("choose %+v = %v, want ErrNoChannelAdmin", wish, err)
		}
	}
	place, err := desk.Choose(t.Context(), home.Wish{Current: currentHome()})
	if err != nil {
		t.Fatal(err)
	}
	if place.Announced() || place.Shown("1") != "1" {
		t.Fatalf("a place without gateway is announced or shown as %q", place.Shown("1"))
	}
	if _, err := desk.Open(t.Context(), place, "demo", i18n.English); !errors.Is(err, home.ErrNoChannelAdmin) {
		t.Fatalf("open = %v, want ErrNoChannelAdmin", err)
	}
}

func TestAChannelThatHoldsNoConversationCannotBeAHome(t *testing.T) {
	_, err := newWorld().desk.Choose(t.Context(), home.Wish{Current: currentHome(), Under: "a-text"})
	refused, ok := errors.AsType[*home.ChannelKindError](err)
	if !ok || refused.Channel != "a-text" {
		t.Fatalf("err = %v, want a ChannelKindError on a-text", err)
	}
}

func TestAGatewayThatDoesNotAnswerIsNamedInTheLanguageOfTheReader(t *testing.T) {
	messages := clitext.NewMessages()
	cases := []struct {
		name    string
		english string
		french  string
		run     func(world) error
	}{
		{"looking at a home", "inspect channel: gateway down", "inspection du salon : gateway down", func(w world) error {
			_, err := w.desk.Choose(t.Context(), home.Wish{Current: currentHome(), Under: "a-category"})
			return err
		}},
		{"checking a salon", "inspect channel: gateway down", "inspection du salon : gateway down", func(w world) error {
			return w.desk.CheckSalon(t.Context(), "chat", "a-text")
		}},
		{"opening a channel", "create channel: gateway down", "création du salon : gateway down", func(w world) error {
			_, err := openedAt(t, w, currentHome())
			return err
		}},
		{"opening a post", "create forum post: gateway down", "création du message de forum : gateway down", func(w world) error {
			_, err := openedAt(t, w, home.Ref{ID: "f", Type: home.Forum})
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld()
			w.chat.err = errGatewayDown
			err := tc.run(w)
			if !errors.Is(err, errGatewayDown) {
				t.Fatalf("err = %v, want its cause kept", err)
			}
			if french, _ := messages.ErrorText(i18n.French, err); french != tc.french {
				t.Fatalf("french = %q, want %q", french, tc.french)
			}
			if err.Error() != tc.english {
				t.Fatalf("Error() = %q, want %q", err.Error(), tc.english)
			}
		})
	}
}

func openedAt(t *testing.T, w world, current home.Ref) (home.Opened, error) {
	t.Helper()
	place, err := w.desk.Choose(t.Context(), home.Wish{Current: current})
	if err != nil {
		t.Fatal(err)
	}
	return w.desk.Open(t.Context(), place, "demo", i18n.French)
}

func TestAConversationOpensAsItsHomeHoldsThem(t *testing.T) {
	w := newWorld()
	channel, err := openedAt(t, w, currentHome())
	if err != nil {
		t.Fatal(err)
	}
	if channel != (home.Opened{Channel: "chat-channel", Type: "text", Owned: true}) || !slices.Equal(w.chat.opened, []opening{{under: "current", title: "demo"}}) {
		t.Fatalf("category opened %+v by %+v", channel, w.chat.opened)
	}
	post, err := openedAt(t, w, home.Ref{ID: "f", Type: home.Forum})
	if err != nil {
		t.Fatal(err)
	}
	words := clitext.NewMessages().For(i18n.French).Text(clitext.HostSessionStartedPost, clitext.Params{clitext.ParamName: "demo"})
	if post != (home.Opened{Channel: "chat-post", Type: home.Forum, Owned: true}) || !slices.Equal(w.chat.posted, []opening{{under: "f", title: "demo", words: words}}) {
		t.Fatalf("forum opened %+v by %+v", post, w.chat.posted)
	}
}

func TestAHomeOfAnUnknownTypeOpensNothing(t *testing.T) {
	_, err := openedAt(t, newWorld(), home.Ref{ID: "x", Type: "thread"})
	refused, ok := errors.AsType[*home.UnsupportedTypeError](err)
	if !ok || refused.Type != "thread" {
		t.Fatalf("err = %v, want an UnsupportedTypeError on thread", err)
	}
}

func TestAnAdoptedConversationIsTakenAsItIs(t *testing.T) {
	w := newWorld()
	opened, err := w.desk.Open(t.Context(), home.Place{Adopted: "42"}, "demo", i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if opened != (home.Opened{Channel: "42", Type: "text"}) || len(w.chat.opened) != 0 {
		t.Fatalf("opened %+v by %+v, want conversation 42 with nothing opened", opened, w.chat.opened)
	}
}

func TestAnAdoptedConversationIsAnnouncedByItsOnlyGateway(t *testing.T) {
	cases := []struct {
		name     string
		adopted  string
		gateways []string
		shown    string
		silent   bool
	}{
		{name: "its gateway runs", adopted: "42", gateways: []string{"wireless"}, shown: "wireless:1"},
		{name: "its gateway does not run", adopted: "42", gateways: []string{"radio"}, shown: "1", silent: true},
		{name: "it follows several gateways", adopted: "42", gateways: []string{"chat", "wireless"}, shown: "chat:1"},
		{name: "it opened its own conversation", gateways: []string{"wireless"}, shown: "chat:1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld()
			place, err := w.desk.Choose(t.Context(), home.Wish{Current: currentHome(), Adopted: tc.adopted})
			if err != nil {
				t.Fatal(err)
			}
			place, err = w.desk.AnnouncedBy(place, tc.gateways)
			if err != nil {
				t.Fatal(err)
			}
			if place.Shown("1") != tc.shown || place.Announced() == tc.silent {
				t.Fatalf("shown as %q, announced %t, want %q and %t", place.Shown("1"), place.Announced(), tc.shown, !tc.silent)
			}
		})
	}
}

func TestOnlyAPlaceWithAChatGatewayIsServedByChat(t *testing.T) {
	cases := []struct {
		place home.Place
		want  bool
	}{
		{home.Place{Home: currentHome()}, true},
		{home.Place{Home: home.TerminalRef()}, false},
		{home.Place{Home: home.TerminalRef(), Adopted: "42"}, true},
	}
	for _, tc := range cases {
		if got := tc.place.ServedByChat(); got != tc.want {
			t.Errorf("%+v served by chat = %t, want %t", tc.place, got, tc.want)
		}
	}
}

func TestAHomeIsServedByAGatewayOnlyWhenItIsAPlaceOfAChat(t *testing.T) {
	running := []plugin.GatewaySet{{Gateway: struct{ gateway.Gateway }{}, Admin: struct{ gateway.ChannelAdmin }{}}}
	for kind, want := range map[string]bool{home.Category: true, home.Forum: true, home.Terminal: false} {
		if _, served := home.ServedBy(running, home.Ref{ID: "place", Type: kind}); served != want {
			t.Errorf("a home of type %s is served = %v, want %v", kind, served, want)
		}
	}
}

func TestASalonOpensUnderTheHomeOfItsGateway(t *testing.T) {
	w := newWorld()
	salon, err := w.desk.OpenSalon(t.Context(), "wireless", "a-category", "demo", i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if salon != "wireless-channel" || !slices.Equal(w.wireless.opened, []opening{{under: "a-category", title: "demo"}}) {
		t.Fatalf("opened %q by %+v", salon, w.wireless.opened)
	}
	if err := w.desk.DiscardSalon(t.Context(), "wireless", salon); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.wireless.archived, []string{salon}) || len(w.chat.archived) != 0 {
		t.Fatalf("archived %v by its gateway and %v by the home", w.wireless.archived, w.chat.archived)
	}
	if _, err := w.desk.OpenSalon(t.Context(), "wireless", "a-text", "demo", i18n.English); err == nil {
		t.Fatal("a salon opened under a text channel")
	}
}

func TestASalonOfAGatewayThatDoesNotRunIsRefused(t *testing.T) {
	desk := newWorld().desk
	_, opened := desk.OpenSalon(t.Context(), "radio", "a-category", "demo", i18n.English)
	for name, err := range map[string]error{
		"open": opened, "discard": desk.DiscardSalon(t.Context(), "radio", "1"), "check": desk.CheckSalon(t.Context(), "radio", "1"),
	} {
		if !errors.Is(err, home.ErrNoChannelAdmin) {
			t.Errorf("%s = %v, want ErrNoChannelAdmin", name, err)
		}
	}
}

func TestASalonMustBeAbleToHoldAConversation(t *testing.T) {
	desk := newWorld().desk
	for channel, want := range map[string]error{"a-category": home.ErrSalonNotText, "a-forum": home.ErrSalonNotText, "a-text": nil} {
		if err := desk.CheckSalon(t.Context(), "chat", channel); !errors.Is(err, want) {
			t.Errorf("check %s = %v, want %v", channel, err, want)
		}
	}
}

func TestTheChannelOfASessionIsNamedByTheGatewayThatHoldsIt(t *testing.T) {
	cases := []struct {
		name string
		talk home.Conversation
		want string
	}{
		{"opened at home", home.Conversation{Channel: "1", Owned: true, Gateways: []string{"wireless"}}, "chat:1"},
		{"adopted on one gateway", home.Conversation{Channel: "1", Gateways: []string{"wireless"}}, "wireless:1"},
		{"adopted on a gateway that does not run", home.Conversation{Channel: "1", Gateways: []string{"radio"}}, "1"},
		{"adopted on several gateways", home.Conversation{Channel: "1", Gateways: []string{"chat", "wireless"}}, "chat:1"},
		{"in the terminal", home.Conversation{Channel: "terminal/alpha", Owned: true}, "screen:terminal/alpha"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := newWorld().desk.Shown(tc.talk); got != tc.want {
				t.Fatalf("shown as %q, want %q", got, tc.want)
			}
		})
	}
	if got := deskWithoutGateway().Shown(home.Conversation{Channel: "terminal/alpha", Owned: true}); got != "terminal/alpha" {
		t.Fatalf("without gateway shown as %q, want the raw id", got)
	}
}

func TestClosingTidiesEverythingOpenedForTheSessionAndNothingElse(t *testing.T) {
	w := newWorld()
	talk := home.Conversation{Channel: "1", Owned: true, Salons: map[string]string{"wireless": "2"}}
	if left := w.desk.Tidy(t.Context(), talk); len(left) != 0 {
		t.Fatalf("left open: %v", left)
	}
	if !slices.Equal(w.chat.archived, []string{"1"}) || !slices.Equal(w.wireless.archived, []string{"2"}) {
		t.Fatalf("archived %v at home and %v on the other gateway", w.chat.archived, w.wireless.archived)
	}
	guest := newWorld()
	if left := guest.desk.Tidy(t.Context(), home.Conversation{Channel: "1"}); len(left) != 0 || len(guest.chat.archived) != 0 {
		t.Fatalf("an adopted conversation was archived %v, or left %v", guest.chat.archived, left)
	}
}

func TestWhatStaysOpenIsReportedOneByOne(t *testing.T) {
	w := newWorld()
	w.chat.err = errGatewayDown
	talk := home.Conversation{Channel: "1", Owned: true, Salons: map[string]string{"radio": "3", "wireless": "2"}}
	left := w.desk.Tidy(t.Context(), talk)
	if len(left) != 2 || !errors.Is(left[0], home.ErrNoChannelAdmin) || !errors.Is(left[1], errGatewayDown) {
		t.Fatalf("left = %v, want the salon of radio then the channel at home", left)
	}
	if !slices.Equal(w.wireless.archived, []string{"2"}) {
		t.Fatalf("archived %v, want the other salon archived all the same", w.wireless.archived)
	}
	alone := deskWithoutGateway().Tidy(t.Context(), home.Conversation{Channel: "1", Owned: true})
	if len(alone) != 1 || !errors.Is(alone[0], home.ErrNoChannelAdmin) {
		t.Fatalf("without gateway left = %v, want ErrNoChannelAdmin", alone)
	}
}
