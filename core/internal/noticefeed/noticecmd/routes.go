package noticecmd

import (
	"context"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
)

const (
	verbRoutes   = "routes"
	verbRoute    = "route"
	paramEvent   = "event"
	paramSurface = "surface"
	paramValue   = "value"
	valueOn      = "on"
	valueOff     = "off"
	surfaceSep   = ", "
)

type routeListing struct {
	Routes map[string][]string `json:"routes"`
}

func (l routeListing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	text := messages.For(lang)
	rows := make([]string, 0, len(noticeroute.Events()))
	for _, event := range noticeroute.Events() {
		rows = append(rows, text.Text(clitext.NoticeRouteRow, clitext.Params{
			clitext.ParamName:     string(event),
			clitext.ParamSurfaces: surfacesText(text, l.Routes[string(event)]),
		}))
	}
	return strings.Join(rows, "\n"), nil
}

func surfacesText(text *clitext.Translator, surfaces []string) string {
	if len(surfaces) == 0 {
		return text.Text(clitext.NoticeRouteNone, nil)
	}
	return strings.Join(surfaces, surfaceSep)
}

func (n Needs) routes(_ context.Context, _ command.Input) (contracts.Result, error) {
	return contracts.DataResult(n.routeListing()), nil
}

func (n Needs) route(_ context.Context, input command.Input) (contracts.Result, error) {
	event, known := noticeroute.ParseEvent(input.Get(paramEvent))
	if !known {
		return contracts.Result{}, n.refuse(clitext.HostFaultNoticeEvent, clitext.Params{clitext.ParamValue: input.Get(paramEvent), clitext.ParamAllowed: joinEvents()})
	}
	value := input.Get(paramValue)
	if value != valueOn && value != valueOff {
		return contracts.Result{}, n.refuse(clitext.HostFaultNoticeValue, clitext.Params{clitext.ParamValue: value, clitext.ParamAllowed: valueOn + surfaceSep + valueOff})
	}
	if !noticeroute.ReachesGateways(event) {
		return contracts.Result{}, n.refuse(clitext.HostFaultNoticeApp, clitext.Params{clitext.ParamValue: string(event)})
	}
	surface := input.Get(paramSurface)
	surfaces := n.Surfaces()
	if !slices.Contains(surfaces, surface) {
		return contracts.Result{}, n.refuse(clitext.HostFaultNoticeSurface, clitext.Params{clitext.ParamValue: surface, clitext.ParamAllowed: strings.Join(surfaces, surfaceSep)})
	}
	if _, err := n.Routes.ChangeNoticePolicy(func(current noticeroute.Policy) noticeroute.Policy {
		return current.With(event, surface, value == valueOn)
	}); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(n.routeListing()), nil
}

func (n Needs) routeListing() routeListing {
	policy := n.Routes.NoticePolicy()
	surfaces := n.Surfaces()
	listing := routeListing{Routes: make(map[string][]string)}
	for _, event := range noticeroute.Events() {
		listing.Routes[string(event)] = policy.Reaching(event, surfaces)
	}
	return listing
}

func (n Needs) refuse(key clitext.Key, params clitext.Params) error {
	return clitext.Refuse(n.Messages, clitext.Refusal{Key: key, Params: clitext.Printable(params)})
}

func joinEvents() string {
	names := make([]string, 0, len(noticeroute.Events()))
	for _, event := range noticeroute.Events() {
		names = append(names, string(event))
	}
	return strings.Join(names, surfaceSep)
}
