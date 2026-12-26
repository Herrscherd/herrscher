package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

type kindedNoticeGateway struct {
	*noticeGateway

	kind string
}

func (g kindedNoticeGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind, Category: contracts.CategoryGateway}
}

func TestAGatewayWithoutChannelAdminNamesItsConversationsAndOpensNone(t *testing.T) {
	chat := labeledAdmin{"chat"}
	admins := gatewayAdmins([]Deps{
		{Gateway: kindedNoticeGateway{newNoticeGateway(), "chat"}, Admin: chat},
		{Gateway: kindedNoticeGateway{newNoticeGateway(), "wireless"}},
	})

	if admins["chat"] != home.Admin(chat) {
		t.Fatalf("the home gateway lost its own admin: %T", admins["chat"])
	}
	own := admins["wireless"]
	if own.ChannelRef("42") != "42" {
		t.Fatalf("ref = %q", own.ChannelRef("42"))
	}
	if _, err := own.CreateUnder(t.Context(), "home", "x"); !errors.Is(err, errGatewayHasNoChannels) {
		t.Fatalf("create under = %v", err)
	}
}

func TestAnAccountNoticeReachesTheGatewayTheSessionAdopted(t *testing.T) {
	chat := newNoticeGateway()
	wireless := newNoticeGateway()
	notices := newGatewayNotices([]Deps{
		{Gateway: kindedNoticeGateway{chat, "chat"}, Admin: labeledAdmin{"chat"}},
		{Gateway: kindedNoticeGateway{wireless, "wireless"}},
	}, nil)
	notice := contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}

	notices.Notify(t.Context(), "", home.Ref{ID: "home", Type: "forum"}, []string{"wireless"}, "42", i18n.English, notice)

	record := awaitNotice(t, wireless)
	if record.conv != (contracts.Conversation{Gateway: "wireless", ID: "42"}) {
		t.Fatalf("delivered to %+v", record.conv)
	}
	if len(chat.delivered) != 0 {
		t.Fatal("the home gateway also got the notice")
	}
}

func TestAnAccountNoticeForAGatewayThatIsNotRunningIsDropped(t *testing.T) {
	chat := newNoticeGateway()
	notices := newGatewayNotices([]Deps{{Gateway: kindedNoticeGateway{chat, "chat"}, Admin: labeledAdmin{"chat"}}}, nil)
	notice := contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}

	notices.Notify(t.Context(), "", home.Ref{ID: "home", Type: "forum"}, []string{"wireless"}, "43", i18n.English, notice)

	if len(chat.delivered) != 0 {
		t.Fatal("the home gateway got the notice of a conversation it does not own")
	}
}
