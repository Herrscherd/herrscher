package manager

import (
	"context"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func (h *Handler) checkSessionConnection(ctx context.Context, runtime runtimeChoice, account, connection string) error {
	if connection == "" {
		return nil
	}
	if account != "" {
		return h.failure(clitext.HostErrAccountConnection, clitext.Params{clitext.ParamConnection: connection, clitext.ParamAccount: account}, ErrAccountConnection)
	}
	if h.validateConnection == nil {
		return h.failure(clitext.HostErrConnectionUnverified, clitext.Params{clitext.ParamConnection: connection}, ErrConnectionUnverified)
	}
	vendor, err := h.launchVendor(runtime)
	if err != nil {
		return h.causedBy(clitext.HostErrConnectionVendor, clitext.Params{clitext.ParamConnection: connection}, err, ErrAccountVendor)
	}
	if vendor == "" {
		return h.failure(clitext.HostErrConnectionVendor, clitext.Params{clitext.ParamConnection: connection}, ErrAccountVendor)
	}
	return h.validateConnection(ctx, vendor, connection)
}
