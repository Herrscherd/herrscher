package manager

import (
	"context"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func (h *Handler) sessionGatewaysRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	operands := slices.Clone(input.Rest)
	name, ok := input.Lookup(nameParam)
	if !ok {
		if len(operands) == 0 {
			return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
		}
		name, operands = operands[0], operands[1:]
	}
	kinds, err := h.channelGatewayKinds(operands)
	if err != nil {
		return contracts.Result{}, err
	}
	sess, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &SessionNotFoundError{Name: name}
	}
	if terminalOnlySession(sess.Gateways, sess.ChannelID) {
		return contracts.Result{}, h.keyed(clitext.SessionGatewaysTerminalOnly, clitext.Params{clitext.ParamName: name})
	}
	if err := h.persisted(func() error { return h.st.SetSessionGateways(name, kinds) }); err != nil {
		return contracts.Result{}, h.labelled("persist", clitext.HostErrPersist, err)
	}
	return contracts.DataResult(h.text(clitext.SessionGatewaysSet, clitext.Params{clitext.ParamName: name, clitext.ParamKind: strings.Join(kinds, ", ")})), nil
}

func (h *Handler) channelGatewayKinds(operands []string) ([]string, error) {
	var kinds []string
	for _, operand := range operands {
		for part := range strings.SplitSeq(operand, ",") {
			kind := strings.ToLower(strings.TrimSpace(part))
			if kind == "" || slices.Contains(kinds, kind) {
				continue
			}
			if err := h.checkChannelGatewayKind(kind); err != nil {
				return nil, err
			}
			kinds = append(kinds, kind)
		}
	}
	if len(kinds) == 0 {
		return nil, h.keyed(clitext.SessionGatewaysMissing, nil)
	}
	return kinds, nil
}

func (h *Handler) checkChannelGatewayKind(kind string) error {
	if kind == terminalPlace {
		return h.keyed(clitext.SessionGatewaysTerminal, clitext.Params{clitext.ParamKind: kind})
	}
	known := h.knownChannelGateways()
	if !slices.Contains(known, kind) {
		return h.keyed(clitext.SessionGatewaysUnknown, clitext.Params{clitext.ParamKind: kind, clitext.ParamWant: strings.Join(known, ", ")})
	}
	return nil
}

func (h *Handler) knownChannelGateways() []string {
	var known []string
	for _, kind := range h.gatewayKinds {
		if kind != terminalPlace && !slices.Contains(known, kind) {
			known = append(known, kind)
		}
	}
	return known
}

func terminalOnlySession(gateways []string, channelID string) bool {
	return slices.Equal(gateways, []string{terminalPlace}) || strings.HasPrefix(channelID, terminalPlace+"/")
}
