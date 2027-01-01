package host

import (
	"context"
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errGatewayHasNoChannels = localized.CauseError("this gateway manages no channels")

type channelAdmins struct {
	home     gateway.ChannelAdmin
	homeKind string
	terminal home.Admin
	gateways map[string]home.Admin
	cut      func(kind string) bool
}

func channelAdminsOf(gws []Deps, current home.Ref, cut func(kind string) bool) channelAdmins {
	terminal := newTerminalChannelAdmin()
	return channelAdmins{home: adminForHome(gws, current, terminal), homeKind: homeKindOf(gws, current), terminal: terminal, gateways: gatewayAdmins(gws), cut: cut}
}

func homeKindOf(gws []Deps, current home.Ref) string {
	if !home.KindOf(current.Type).HasChatGateway() {
		return ""
	}
	if gatewaySet, ok := home.ServedBy(gws, current); ok {
		return gatewaySet.Gateway.Manifest().Kind
	}
	return ""
}

func (a channelAdmins) desk(messages *clitext.Messages) *home.Desk {
	return home.New(home.Needs{Messages: messages, Home: a.home, HomeKind: a.homeKind, Terminal: a.terminal, Gateways: a.gateways, Cut: a.cut})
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
