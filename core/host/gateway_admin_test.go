package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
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
