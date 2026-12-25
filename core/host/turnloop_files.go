package host

import (
	"context"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
)

func fileSendersOf(gateways []contracts.Gateway) map[string]contracts.FileSender {
	senders := make(map[string]contracts.FileSender, len(gateways))
	for _, gateway := range gateways {
		if sender, ok := gateway.(contracts.FileSender); ok {
			senders[gateway.Manifest().Kind] = sender
		}
	}
	return senders
}

func (d *sessionDriver) fileNotices() outfiles.Notices {
	return outfiles.Notices{Text: d.hostText}
}

func (d *sessionDriver) sendReplyFiles(ctx context.Context, room audience.Room, sender contracts.FileSender, files []contracts.OutboundFile) {
	parcel := outfiles.Parcel{
		Sender:       sender,
		Conversation: d.audience.Conversation(room),
		Files:        files,
		Unsent:       func(unsent []contracts.OutboundFile) { d.noticeUnsentFiles(ctx, room, unsent) },
		Log:          slog.Default(),
	}
	parcel.Send(ctx)
}

func (d *sessionDriver) noticeUnsentFiles(ctx context.Context, room audience.Room, files []contracts.OutboundFile) {
	if d.quiet.Active() {
		return
	}
	d.delivery.Emit(ctx, room, contracts.Event{T: eventwire.EventStatus, Text: d.fileNotices().Failed(files)})
}
