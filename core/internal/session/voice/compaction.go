package voice

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
)

var _ compaction.Voice = (*Voice)(nil)

// Fail tells that a compaction failed. A conversation gets the bare failure when its gateway shows the
// notice of it, and during the quiet hours.
func (v *Voice) Fail(ctx context.Context, failure compaction.Failure) {
	v.Publish(failure.Event)
	if v.Elsewhere() {
		return
	}
	for _, room := range v.needs.Audience.Rooms(audience.Stream) {
		if v.needs.Quiet.Active() || v.offered(ctx, room, failure) {
			v.needs.Delivery.Emit(ctx, room, failure.Bare)
			continue
		}
		v.needs.Delivery.Emit(ctx, room, failure.Event)
	}
}

func (v *Voice) offered(ctx context.Context, room audience.Room, failure compaction.Failure) bool {
	if failure.Notice == nil {
		return false
	}
	return v.needs.Delivery.Offer(ctx, room, *failure.Notice, func() contracts.Event { return failure.Event })
}
