package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalprompt"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

func (d *sessionDriver) prompter() *approvalprompt.Prompter {
	return approvalprompt.New(approvalprompt.Needs{
		Session: d.name,
		Rooms:   d.answeringRooms,
		Publish: func(event contracts.Event) {
			if d.publish != nil {
				d.publish(event)
			}
		},
		Text: d.hostText,
	})
}

func (d *sessionDriver) answeringRooms() []approvalprompt.Room {
	following := d.audience.Rooms(audience.Agreement)
	rooms := make([]approvalprompt.Room, 0, len(following))
	for _, room := range following {
		answering := approvalprompt.Room{Conversation: d.audience.Conversation(room), Gateway: room.Gateway}
		if menus, routes := room.Reader.(contracts.MenuRouter); routes {
			answering.Menus = menus
		}
		rooms = append(rooms, answering)
	}
	return rooms
}

func (d *sessionDriver) remindApproval(ctx context.Context, approvalID string) {
	notice := contracts.Notice{Code: contracts.CodeApprovalReminder, Args: []contracts.Arg{contracts.Text(clitext.ParamName, d.name), contracts.Text("Approval", approvalID)}}
	d.delivery.TellAgreement(ctx, notice)
}
