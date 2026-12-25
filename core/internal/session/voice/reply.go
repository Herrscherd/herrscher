package voice

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/outbox"
)

// Reply shows a reply and sends its files to the conversations that take them. It returns the reply as
// shown, with a line for the files that its readers do not get.
func (v *Voice) Reply(ctx context.Context, event contracts.Event, files outbox.Frame) contracts.Event {
	return v.speak(ctx, event, v.needs.Files.Vet(files), v.needs.Quiet.HoldsEvent)
}

func (v *Voice) carriesFiles() bool {
	for _, room := range v.needs.Audience.Rooms(audience.Reply) {
		if _, ok := v.needs.Senders[room.Kind()]; ok {
			return true
		}
	}
	return false
}

func (v *Voice) inRoom(event contracts.Event, files outbox.Frame, canSend bool) contracts.Event {
	missing := v.notices.Missing(files, canSend)
	if len(missing) > 0 && v.needs.Quiet.Active() {
		return event
	}
	return outfiles.Under(event, missing)
}

func (v *Voice) sendFiles(ctx context.Context, room audience.Room, sender contracts.FileSender, files []contracts.OutboundFile) {
	parcel := outfiles.Parcel{
		Sender:       sender,
		Conversation: v.needs.Audience.Conversation(room),
		Files:        files,
		Unsent:       func(unsent []contracts.OutboundFile) { v.tellUnsent(ctx, room, unsent) },
		Log:          v.needs.Log,
	}
	parcel.Send(ctx)
}

func (v *Voice) tellUnsent(ctx context.Context, room audience.Room, files []contracts.OutboundFile) {
	if v.needs.Quiet.Active() {
		return
	}
	v.needs.Delivery.Emit(ctx, room, contracts.Event{T: eventwire.EventStatus, Text: v.notices.Failed(files)})
}
