package manager

import (
	"context"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
	channels, err := h.channelGatewayKinds(operands)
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
	binding := keepingTerminal(sess.Gateways, channels)
	params := clitext.Params{clitext.ParamName: name, clitext.ParamKind: strings.Join(binding, ", ")}
	if state.SameGateways(sess.Gateways, binding) {
		return contracts.DataResult(h.warnedNotRunning(h.text(clitext.SessionGatewaysUnchanged, params), channels)), nil
	}
	if err := h.persisted(func() error { return h.st.SetSessionGateways(name, binding) }); err != nil {
		return contracts.Result{}, h.labelled("persist", clitext.HostErrPersist, err)
	}
	return contracts.DataResult(h.warnedNotRunning(h.text(clitext.SessionGatewaysSet, params), channels)), nil
}

func keepingTerminal(current, channels []string) []string {
	if slices.Contains(current, terminalPlace) {
		return append(slices.Clone(channels), terminalPlace)
	}
	return channels
}

func (h *Handler) warnedNotRunning(reply string, channels []string) string {
	stopped := h.notRunning(channels)
	if len(stopped) == 0 {
		return reply
	}
	return reply + "\n" + h.text(clitext.SessionGatewaysNotRunning, clitext.Params{clitext.ParamKind: strings.Join(stopped, ", ")})
}

func (h *Handler) notRunning(kinds []string) []string {
	if h.runningGateways == nil {
		return nil
	}
	var stopped []string
	for _, kind := range kinds {
		if !h.runningGateways[kind] {
			stopped = append(stopped, kind)
		}
	}
	return stopped
}

func (h *Handler) channelGatewayKinds(operands []string) ([]string, error) {
	kinds := ParseGateways(strings.Join(operands, ","), false, nil)
	if len(kinds) == 0 {
		return nil, h.keyed(clitext.SessionGatewaysMissing, nil)
	}
	for _, kind := range kinds {
		if err := h.checkChannelGatewayKind(kind); err != nil {
			return nil, err
		}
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
