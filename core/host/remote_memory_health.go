package host

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/localized"
)

func (options Options) askedRemoteMemory() func(ctx context.Context) health.RemoteMemory {
	if options.RemoteMemory == nil {
		return nil
	}
	return options.RemoteMemory.health
}

func (r *RemoteMemory) health(ctx context.Context) health.RemoteMemory {
	link, loan, err := r.open(ctx)
	if err != nil {
		return health.RemoteMemory{Reason: reasonOf(err)}
	}
	defer obs.CloseRead(loan)
	serving := health.RemoteMemory{Instance: link.speaker.instance, Addr: link.speaker.addr}
	if refusal := link.refusal(); refusal != nil {
		serving.Reason = reasonOf(refusal)
	}
	return serving
}

func reasonOf(err error) *health.Reason {
	if failure, ok := errors.AsType[*localized.Error](err); ok {
		return &health.Reason{Key: failure.Key(), Params: failure.Params()}
	}
	if sentinel, ok := errors.AsType[localized.SentinelError](err); ok {
		return &health.Reason{Key: sentinel.Key()}
	}
	if unresolved, ok := errors.AsType[*RemoteResolveError](err); ok {
		err = unresolved.Err
	}
	return &health.Reason{Key: clitext.HealthRemoteUnreachable, Cause: err.Error()}
}
