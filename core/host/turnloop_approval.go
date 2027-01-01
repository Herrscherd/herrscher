package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalprompt"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
)

func prompterOf(session *live.Session) *approvalprompt.Prompter {
	return approvalprompt.New(approvalprompt.Needs{
		Session: session.Name,
		Rooms:   func() []approvalprompt.Room { return answeringRooms(session) },
		Publish: session.Publish,
		Text:    session.Tongue.Text,
	})
}

func answeringRooms(session *live.Session) []approvalprompt.Room {
	following := session.Audience.Rooms(audience.Agreement)
	policy := session.Delivery.Policy()
	origin := session.Voice.Origin()
	rooms := make([]approvalprompt.Room, 0, len(following))
	for _, room := range following {
		conversation := session.Audience.Conversation(room)
		place := session.Delivery.PlaceOf(conversation.Gateway)
		if !asksPlace(policy, origin, place) {
			continue
		}
		answering := approvalprompt.Room{Conversation: conversation, Gateway: room.Gateway}
		if menus, routes := room.Reader.(gateway.MenuRouter); routes {
			answering.Menus = menus
		}
		rooms = append(rooms, answering)
	}
	return rooms
}

func asksPlace(policy noticeroute.Policy, origin noticeroute.Origin, place noticeroute.Place) bool {
	return policy.AdmitsEvent(noticeroute.Approval, place.Surface) && policy.AdmitsStream(noticeroute.StreamApprovals, place) && policy.AsksOn(origin, place.Surface)
}

func remindApproval(ctx context.Context, session *live.Session, approvalID string) {
	notice := contracts.Notice{Code: contracts.CodeApprovalReminder, Args: []contracts.Arg{contracts.Text(clitext.ParamName, session.Name), contracts.Text("Approval", approvalID)}}
	session.Delivery.TellAgreement(ctx, notice)
}
