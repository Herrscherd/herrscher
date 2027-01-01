package memorylink

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/localized"
)

// Serving is the instance that serves the remote memory and its address, empty when none does. Reason is nil unless
// the memory refuses every borrower or the new ones.
type Serving struct {
	Instance string
	Addr     string
	Reason   *Reason
}

// Reason is why the remote memory refuses: a catalogue key with its parameters, and the raw cause when it has one.
type Reason struct {
	Key    clitext.Key
	Params clitext.Params
	Cause  string
}

// Serving asks who serves the memory, over the connection every borrower shares.
func (r *Remote) Serving(ctx context.Context) Serving {
	link, loan, err := r.open(ctx)
	if err != nil {
		return Serving{Reason: reasonOf(err)}
	}
	defer obs.CloseRead(loan)
	serving := Serving{Instance: link.speaker.instance, Addr: link.speaker.addr}
	if refusal := link.refusal(); refusal != nil {
		serving.Reason = reasonOf(refusal)
	}
	return serving
}

func reasonOf(err error) *Reason {
	if failure, ok := errors.AsType[*localized.Error](err); ok {
		return &Reason{Key: failure.Key(), Params: failure.Params()}
	}
	if sentinel, ok := errors.AsType[localized.SentinelError](err); ok {
		return &Reason{Key: sentinel.Key()}
	}
	if unresolved, ok := errors.AsType[*ResolveError](err); ok {
		err = unresolved.Err
	}
	return &Reason{Key: clitext.HealthRemoteUnreachable, Cause: err.Error()}
}
