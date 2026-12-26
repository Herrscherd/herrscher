package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalprompt"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

func (d *live.Session) prompter() *approvalprompt.Prompter {
	return approvalprompt.New(approvalprompt.Needs{
		Session: d.Name,
		Rooms:   d.answeringRooms,
		Publish: d.Publish,
		Text:    d.Tongue.Text,
	})
}

func (d *live.Session) answeringRooms() []approvalprompt.Room {
	following := d.Audience.Rooms(audience.Agreement)
	rooms := make([]approvalprompt.Room, 0, len(following))
	for _, room := range following {
		answering := approvalprompt.Room{Conversation: d.Audience.Conversation(room), Gateway: room.Gateway}
		if menus, routes := room.Reader.(contracts.MenuRouter); routes {
			answering.Menus = menus
		}
		rooms = append(rooms, answering)
	}
	return rooms
}

func (d *live.Session) remindApproval(ctx context.Context, approvalID string) {
	notice := contracts.Notice{Code: contracts.CodeApprovalReminder, Args: []contracts.Arg{contracts.Text(clitext.ParamName, d.Name), contracts.Text("Approval", approvalID)}}
	d.Delivery.TellAgreement(ctx, notice)
}
