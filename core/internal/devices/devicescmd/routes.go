package devicescmd

import (
	"context"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
)

// RoutesName is the command that lists the routes to the daemon.
const RoutesName = "routes"

// Routes returns the command that shows how a device reaches the daemon.
func Routes(served func() devicelink.Routes) (command.LeafNode, error) {
	name, err := command.ParseName(RoutesName)
	if err != nil {
		return command.LeafNode{}, err
	}
	return command.Leaf(name, contracts.EffectRead, func(_ context.Context, _ command.Input) (contracts.Result, error) {
		return contracts.DataResult(routesView{Routes: served()}), nil
	}).Role(contracts.RoleViewer), nil
}

type routesView struct {
	devicelink.Routes
}

func (r routesView) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	text := messages.For(lang)
	if len(r.Routes.Routes) == 0 {
		return text.Text(clitext.HostRouteNone, nil), nil
	}
	lines := make([]string, 0, len(r.Routes.Routes)+1)
	for _, route := range r.Routes.Routes {
		lines = append(lines, text.Text(clitext.HostRouteRow, clitext.Params{
			clitext.ParamPreference: strconv.Itoa(route.Preference),
			clitext.ParamKind:       string(route.Kind),
			clitext.ParamTarget:     routeTarget(text, route),
		}))
	}
	if r.Authority != "" {
		lines = append(lines, text.Text(clitext.HostRouteAuthority, clitext.Params{clitext.ParamPin: r.Authority}))
	}
	return strings.Join(lines, "\n"), nil
}

func routeTarget(text *clitext.Translator, route devicelink.Route) string {
	if route.Kind == devicelink.RouteSSH {
		return text.Text(clitext.HostRouteProxy, nil)
	}
	return strings.Join(route.Addresses, ", ")
}
