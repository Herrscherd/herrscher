package homenotice_test

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/homenotice"
)

type channels struct{ gateway.ChannelAdmin }

type muteGateway struct {
	gateway.Gateway

	kind string
}

func (g muteGateway) Manifest() contracts.Manifest { return contracts.Manifest{Kind: g.kind} }

type shown struct {
	conversation contracts.Conversation
	lang         i18n.Language
	code         contracts.Code
}

type noticeGateway struct {
	muteGateway

	refusal error
	shown   []shown
}

func (g *noticeGateway) Notify(_ context.Context, conversation contracts.Conversation, lang i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	g.shown = append(g.shown, shown{conversation: conversation, lang: lang, code: notice.Code})
	return "", g.refusal
}

func gatewayCalled(kind string) *noticeGateway {
	return &noticeGateway{muteGateway: muteGateway{kind: kind}}
}

type stalledGateway struct {
	muteGateway

	gaveUp error
}

func (g *stalledGateway) Notify(ctx context.Context, _ contracts.Conversation, _ i18n.Language, _ contracts.Notice) (contracts.MessageID, error) {
	<-ctx.Done()
	g.gaveUp = ctx.Err()
	return "", ctx.Err()
}

type bench struct {
	running   []plugin.GatewaySet
	holds     func(contracts.Notice) bool
	enabled   func(string) bool
	routes    func() noticeroute.Policy
	announced []string
	log       strings.Builder
}

func (b *bench) teller() *homenotice.Teller {
	return homenotice.New(homenotice.Needs{
		Gateways: b.running,
		Announce: func(session string, _ contracts.Notice) { b.announced = append(b.announced, session) },
		Holds:    b.holds,
		Enabled:  b.enabled,
		Routes:   b.routes,
		Log:      slog.New(slog.NewTextHandler(&b.log, nil)),
	})
}

func (b *bench) tell(ctx context.Context, under home.Ref, gateways ...string) {
	teller := b.teller()
	teller.Notify(ctx, "alpha", under, gateways, "chan-1", i18n.English, fallbackNotice())
	teller.Wait()
}

func fallbackNotice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}
}

func forum() home.Ref { return home.Ref{ID: "home", Type: home.Forum} }

func TestANoticeReachesTheGatewayOfTheHomeInTheLanguageOfTheSession(t *testing.T) {
	chat := gatewayCalled("chat")
	desk := bench{running: []plugin.GatewaySet{{Gateway: chat, Admin: channels{}}}}
	desk.tell(t.Context(), forum())
	want := []shown{{conversation: contracts.Conversation{Gateway: "chat", ID: "chan-1"}, lang: i18n.English, code: contracts.CodeAccountFallback}}
	if !slices.Equal(chat.shown, want) {
		t.Fatalf("shown %+v, want %+v", chat.shown, want)
	}
	if !slices.Equal(desk.announced, []string{"alpha"}) {
		t.Fatalf("announced for %v, want the session once", desk.announced)
	}
}

func TestANoticeGoesToTheOnlyGatewayThatServesItsConversation(t *testing.T) {
	cases := []struct {
		name     string
		under    home.Ref
		gateways []string
		chat     int
		wireless int
	}{
		{name: "no gateway named goes to the home", under: forum(), chat: 1},
		{name: "several gateways named go to the home", under: forum(), gateways: []string{"chat", "wireless"}, chat: 1},
		{name: "the gateway the session adopted", under: forum(), gateways: []string{"wireless"}, wireless: 1},
		{name: "a gateway that is not running", under: forum(), gateways: []string{"radio"}},
		{name: "a terminal home", under: home.TerminalRef()},
		{name: "no home", under: home.Ref{}},
		{name: "a gateway named from the terminal", under: home.TerminalRef(), gateways: []string{"chat"}, chat: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chat, wireless := gatewayCalled("chat"), gatewayCalled("wireless")
			desk := bench{running: []plugin.GatewaySet{{Gateway: chat, Admin: channels{}}, {Gateway: wireless}}}
			desk.tell(t.Context(), tc.under, tc.gateways...)
			if len(chat.shown) != tc.chat || len(wireless.shown) != tc.wireless {
				t.Fatalf("chat got %d and wireless %d, want %d and %d", len(chat.shown), len(wireless.shown), tc.chat, tc.wireless)
			}
			if dropped := strings.Contains(desk.log.String(), "no gateway for the home"); dropped != (tc.chat+tc.wireless == 0) {
				t.Fatalf("log %q, want a dropped notice logged and only it", desk.log.String())
			}
			if len(desk.announced) != 1 {
				t.Fatalf("announced %d times, want once wherever the notice goes", len(desk.announced))
			}
		})
	}
}

func TestAHeldNoticeIsAnnouncedAndNotShown(t *testing.T) {
	chat := gatewayCalled("chat")
	desk := bench{running: []plugin.GatewaySet{{Gateway: chat, Admin: channels{}}}, holds: func(contracts.Notice) bool { return true }}
	desk.tell(t.Context(), forum())
	if len(chat.shown) != 0 || len(desk.announced) != 1 {
		t.Fatalf("shown %d, announced %d, want the notice announced only", len(chat.shown), len(desk.announced))
	}
}

func TestACutNoticeIsStillAnnouncedButNotShownOnItsGateway(t *testing.T) {
	chat := gatewayCalled("chat")
	policy := noticeroute.Policy{}.With(noticeroute.Quota, "chat", false)
	desk := bench{running: []plugin.GatewaySet{{Gateway: chat, Admin: channels{}}}, routes: func() noticeroute.Policy { return policy }}
	desk.tell(t.Context(), forum())
	if len(chat.shown) != 0 || len(desk.announced) != 1 {
		t.Fatalf("shown %d, announced %d, want the notice announced only", len(chat.shown), len(desk.announced))
	}
}

func TestASwitchedOffGatewayShowsNoNotice(t *testing.T) {
	chat := gatewayCalled("chat")
	desk := bench{running: []plugin.GatewaySet{{Gateway: chat, Admin: channels{}}}, enabled: func(string) bool { return false }}
	desk.tell(t.Context(), forum())
	if len(chat.shown) != 0 || len(desk.announced) != 1 {
		t.Fatalf("shown %d, announced %d, want the notice announced only", len(chat.shown), len(desk.announced))
	}
}

func TestAGatewayThatShowsNoNoticeIsLogged(t *testing.T) {
	desk := bench{running: []plugin.GatewaySet{{Gateway: muteGateway{kind: "chat"}, Admin: channels{}}}}
	desk.tell(t.Context(), forum())
	if !strings.Contains(desk.log.String(), "gateway has no notice sink") {
		t.Fatalf("log %q, want the gateway without notices named", desk.log.String())
	}
}

func TestWithoutAGatewayNothingIsLogged(t *testing.T) {
	desk := bench{}
	desk.tell(t.Context(), forum())
	if desk.log.String() != "" || len(desk.announced) != 1 {
		t.Fatalf("log %q, announced %d, want a silent announcement", desk.log.String(), len(desk.announced))
	}
}

func TestANoticeTheGatewayPostedAsTextCountsAsShown(t *testing.T) {
	chat := gatewayCalled("chat")
	chat.refusal = gateway.ErrNoticeFallbackPosted
	desk := bench{running: []plugin.GatewaySet{{Gateway: chat, Admin: channels{}}}}
	desk.tell(t.Context(), forum())
	if len(chat.shown) != 1 || desk.log.String() != "" {
		t.Fatalf("shown %d times, log %q, want one notice and no complaint", len(chat.shown), desk.log.String())
	}
}

func TestAStalledGatewayHoldsNeitherTheCallerNorTheStopForLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stalled := &stalledGateway{muteGateway: muteGateway{kind: "chat"}}
		desk := bench{running: []plugin.GatewaySet{{Gateway: stalled, Admin: channels{}}}}
		teller := desk.teller()
		ctx, cancel := context.WithCancel(t.Context())
		started := time.Now()
		teller.Notify(ctx, "alpha", forum(), nil, "chan-1", i18n.English, fallbackNotice())
		cancel()
		if held := time.Since(started); held != 0 {
			t.Fatalf("the caller was held %s, want none", held)
		}
		teller.Wait()
		if waited := time.Since(started); waited != delivery.NoticeWait {
			t.Fatalf("the gateway was given %s, want %s even after its caller left", waited, delivery.NoticeWait)
		}
		if !strings.Contains(desk.log.String(), "not rendered by the gateway") {
			t.Fatalf("log %q, want the failed delivery", desk.log.String())
		}
	})
}
