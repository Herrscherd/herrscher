package manager

import (
	"context"
	"errors"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/usage"
)

var (
	// ErrAccountSpent is returned when a new session's account has no quota left and no other account of its vendor has any.
	ErrAccountSpent = errors.New("account spent")
	// ErrAccountExpired is returned when a new session's account has expired and no other account of its vendor can take its place.
	ErrAccountExpired = errors.New("account expired")
)

// SetAccountFallback wires the account balancer of new sessions. Until it is set,
// a new session keeps the account it was planned on.
func (h *Handler) SetAccountFallback(fallback accountFallback) {
	h.fallback = fallback
}

func (h *Handler) balanceAccount(ctx context.Context, runtime runtimeChoice, hostName, planned string, explicit bool) (string, *contracts.Notice, error) {
	if h.fallback == nil || explicit || hostName != "" || h.remoteBackend {
		return planned, nil, nil
	}
	vendor, err := h.launchVendor(runtime)
	if err != nil {
		slog.Warn("account fallback skipped, vendor not resolved", "err", err)
		return planned, nil, nil
	}
	choice := h.fallback.Balance(ctx, vendor, planned)
	switch choice.Outcome {
	case usage.ChoiceSwitched:
		if !h.fallbackTargetUsable(hostName, runtime, choice.To) {
			return planned, nil, nil
		}
		notice := contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", choice.From), contracts.Text("To", choice.To)}}
		return choice.To, &notice, nil
	case usage.ChoiceNoQuota:
		return "", nil, spentAccountError(h, vendor, choice)
	case usage.ChoiceKept:
		if choice.Spent == usage.LimitsExpired {
			return "", nil, spentAccountError(h, vendor, choice)
		}
	}
	return planned, nil, nil
}

func spentAccountError(handler *Handler, vendor string, choice usage.Choice) error {
	params := clitext.Params{clitext.ParamVendor: vendor, clitext.ParamAccount: choice.From}
	if choice.Spent == usage.LimitsExpired {
		return handler.keyed(clitext.HostErrAccountExpired, params, ErrAccountExpired)
	}
	return handler.keyed(clitext.HostErrAccountSpent, params, ErrAccountSpent)
}

func (h *Handler) fallbackTargetUsable(hostName string, runtime runtimeChoice, account string) bool {
	if err := h.checkAccountUsable(hostName, account); err != nil {
		slog.Warn("account fallback target refused, planned account kept", "err", err)
		return false
	}
	if err := h.checkAccount(runtime, account); err != nil {
		slog.Warn("account fallback target refused, planned account kept", "err", err)
		return false
	}
	return true
}

func (h *Handler) announceAccount(ctx context.Context, req createRequest, channelID string) {
	if req.notice == nil {
		return
	}
	var gateways []string
	if req.adopted != "" {
		gateways = req.options.gateways
	}
	h.fallback.Notify(ctx, req.home, gateways, channelID, h.noticeLanguage(req.lang), *req.notice)
}
