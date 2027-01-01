package agentcmd

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errMissingPlace = localized.NewSentinel(clitext.HostErrBotPlaceMissing, "missing conversation")

func (c commands) placeBot(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	kind, _ := input.Lookup(paramGateway)
	kind = strings.TrimSpace(kind)
	text, _ := input.Lookup(paramPlace)
	place := strings.TrimSpace(text)
	if place == "" {
		return contracts.Result{}, errMissingPlace
	}
	if err := c.Agents.KnownBotGateway(kind); err != nil {
		return contracts.Result{}, c.botRefused(err)
	}
	if _, found := c.Agents.Agent(name); !found {
		return contracts.Result{}, &agent.NotFoundError{Name: name}
	}
	desk, hasDesk := c.deskOf(kind)
	if !hasDesk {
		return contracts.Result{}, c.failure(errNoBotDesk, clitext.HostErrBotPlaceNoDesk, clitext.Params{clitext.ParamGateway: kind})
	}
	identifier, err := c.findPlace(ctx, desk, name, kind, place)
	if err != nil {
		return contracts.Result{}, err
	}
	channel := agent.Channel{Gateway: kind, Conversation: identifier}
	placement, err := c.Agents.AddChannel(name, channel)
	if errors.Is(err, agent.ErrNeverAnswers) {
		return contracts.Result{}, c.failure(err, clitext.HostErrBotPlaceNever, clitext.Params{clitext.ParamName: name})
	}
	if err != nil {
		return contracts.Result{}, err
	}
	return c.placed(ctx, name, channel, placement), nil
}

func (c commands) findPlace(ctx context.Context, desk gateway.BotDesk, name, kind, place string) (string, error) {
	bounded, cancel := context.WithTimeout(ctx, c.BotWait)
	defer cancel()
	identifier, err := desk.FindBotPlace(bounded, name, place)
	if err == nil {
		return identifier, nil
	}
	return "", c.placeRefused(name, kind, place, err)
}

func (c commands) placeRefused(name, kind, place string, err error) error {
	switch {
	case errors.Is(err, gateway.ErrNoOwnBot):
		return c.failure(err, clitext.HostErrBotNoOwnBot, clitext.Params{clitext.ParamName: name, clitext.ParamGateway: kind})
	case errors.Is(err, gateway.ErrUnknownBotPlace):
		return c.failure(err, clitext.HostErrBotPlaceUnknown, clitext.Params{clitext.ParamChannel: place, clitext.ParamGateway: kind})
	case errors.Is(err, gateway.ErrAmbiguousBotPlace):
		return c.failure(err, clitext.HostErrBotPlaceAmbiguous, clitext.Params{clitext.ParamChannel: place})
	}
	slog.Warn("bot place not found", "agent", name, "gateway", kind, "err", err)
	return c.failure(err, clitext.HostErrBotPlaceUnreachable, clitext.Params{clitext.ParamGateway: kind})
}

func (c commands) placed(ctx context.Context, name string, channel agent.Channel, placement agent.ChannelPlacement) contracts.Result {
	lines := []string{c.placedLine(name, channel, placement)}
	if !c.refreshBot(ctx, name, channel.Gateway) {
		lines = append(lines, c.text(clitext.HostBotPresenceNotApplied, clitext.Params{clitext.ParamGateway: channel.Gateway}))
	}
	return contracts.DataResult(strings.Join(lines, "\n"))
}

func (c commands) placedLine(name string, channel agent.Channel, placement agent.ChannelPlacement) string {
	if !placement.Added && placement.Previous == gateway.ReplyInChannels {
		return c.text(clitext.HostBotPlaceAlready, clitext.Params{clitext.ParamName: name, clitext.ParamChannel: channel.String()})
	}
	names := make([]string, 0, len(placement.Channels))
	for index := range placement.Channels {
		names = append(names, placement.Channels[index].String())
	}
	return c.text(clitext.HostBotPlace, clitext.Params{clitext.ParamName: name, clitext.ParamChannels: clitext.Enumeration(names)})
}
