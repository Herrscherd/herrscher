package host

import (
	"context"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errConnectionRawTokenLevel = localized.NewSentinel(clitext.HostFaultConnectionRawLevel, "herrscher: this connection hands its raw token only to its owner or an admin share: the key proxy does not run, or the backend declares no upstream and gateway it could narrow")

type connectionHolder interface {
	Hold(ctx context.Context, connID, person string, level contracts.Level) (connection.Hold, error)
}

type holdMemo struct {
	ready bool
	hold  connection.Hold
	err   error
}

func (req BackendRequest) withHoldMemo() BackendRequest {
	if req.held == nil {
		req.held = &holdMemo{}
	}
	return req
}

func (req BackendRequest) connectionHold(ctx context.Context, level contracts.Level) (connection.Hold, error) {
	if req.held == nil {
		return req.resolveHold(ctx, level)
	}
	if !req.held.ready {
		req.held.hold, req.held.err = req.resolveHold(ctx, level)
		req.held.ready = true
	}
	return req.held.hold, req.held.err
}

func (req BackendRequest) resolveHold(ctx context.Context, level contracts.Level) (connection.Hold, error) {
	if req.Person == "" {
		return connection.Hold{}, fmt.Errorf("%w: %q", state.ErrCallerUnlinked, req.Connection)
	}
	hold, err := req.holder.Hold(ctx, req.Connection, req.Person, level)
	if err != nil {
		return connection.Hold{}, fmt.Errorf("%w: %q", err, req.Connection)
	}
	return hold, nil
}

func (req BackendRequest) refundHold() error {
	if req.held == nil {
		return nil
	}
	return req.held.hold.Refund()
}

func tokenLeaseLevel(req BackendRequest, vendor string) contracts.Level {
	_, upstreamDeclared := declaration.UpstreamOf(vendor)
	_, routed := declaration.Gateway(vendor)
	if req.Keys == nil || !upstreamDeclared || !routed {
		return contracts.LevelAdmin
	}
	return contracts.LevelRead
}
