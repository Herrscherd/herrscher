package host

import (
	"context"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errGatewayHasNoChannels = localized.CauseError("this gateway manages no channels")

type channelAdmins struct {
	home     contracts.ChannelAdmin
	terminal home.Admin
	gateways map[string]home.Admin
}

func channelAdminsOf(gws []Deps, current home.Ref) channelAdmins {
	terminal := newTerminalChannelAdmin()
	return channelAdmins{home: adminForHome(gws, current, terminal), terminal: terminal, gateways: gatewayAdmins(gws)}
}

func (a channelAdmins) desk(messages *clitext.Messages) *home.Desk {
	return home.New(home.Needs{Messages: messages, Home: a.home, Terminal: a.terminal, Gateways: a.gateways})
}

type channellessAdmin struct {
	kind string
}

func (a channellessAdmin) Kind(context.Context, string) (string, error) {
	return "", a.refusal()
}

func (a channellessAdmin) CreateUnder(context.Context, string, string) (string, error) {
	return "", a.refusal()
}

func (a channellessAdmin) ForumPost(context.Context, string, string, string) (string, error) {
	return "", a.refusal()
}

func (a channellessAdmin) Archive(context.Context, string) error {
	return a.refusal()
}

func (channellessAdmin) ChannelRef(channelID string) string { return channelID }

func (a channellessAdmin) refusal() error {
	return fmt.Errorf("%s: %w", a.kind, errGatewayHasNoChannels)
}

func gatewayAdmins(gws []Deps) map[string]home.Admin {
	admins := make(map[string]home.Admin)
	for _, dep := range gws {
		if dep.Gateway == nil {
			continue
		}
		kind := dep.Gateway.Manifest().Kind
		if dep.Admin != nil {
			admins[kind] = dep.Admin
			continue
		}
		admins[kind] = channellessAdmin{kind: kind}
	}
	return admins
}
