package host

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/devices"
)

type routeKind string

const (
	routeDirect    routeKind = "direct"
	routeTailscale routeKind = "tailscale"
	routeSSH       routeKind = "ssh"
)

const (
	directPreference = iota + 1
	tailscalePreference
	sshPreference
)

func (k routeKind) preference() int {
	switch k {
	case routeDirect:
		return directPreference
	case routeTailscale:
		return tailscalePreference
	case routeSSH:
		return sshPreference
	}
	return 0
}

type servedRoute struct {
	Kind       routeKind `json:"kind"`
	Preference int       `json:"preference"`
	Addresses  []string  `json:"addresses,omitempty"`
}

type servedRoutes struct {
	Authority string        `json:"authority,omitempty"`
	Routes    []servedRoute `json:"routes"`
}

func newServedRoute(kind routeKind, addresses []string) servedRoute {
	return servedRoute{Kind: kind, Preference: kind.preference(), Addresses: addresses}
}

func announceDeviceRoutes(listeners []*deviceListener) servedRoutes {
	announced := announceRoutes(listeners)
	for _, listener := range listeners {
		listener.announce(announced)
	}
	return announced
}

func announceRoutes(listeners []*deviceListener) servedRoutes {
	var announced servedRoutes
	for _, listener := range listeners {
		announced.Routes = append(announced.Routes, listener.servedRoute())
	}
	if sshRouteServed {
		announced.Routes = append(announced.Routes, newServedRoute(routeSSH, nil))
	}
	slices.SortStableFunc(announced.Routes, func(a, b servedRoute) int {
		return cmp.Compare(a.Preference, b.Preference)
	})
	if len(listeners) > 0 {
		announced.Authority = devices.KeyFingerprint(listeners[0].authority.AuthorityCertificate().RawSubjectPublicKeyInfo)
	}
	return announced
}

const routesName = "routes"

func routesNode(cliMessages *clitext.Messages, lang languageSource, announced servedRoutes) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(routesName)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	return contracts.Leaf(name, contracts.EffectRead, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(announced.render(cliMessages, lang(), input.JSON))
	}).Role(contracts.RoleViewer), nil
}

func (r servedRoutes) render(cliMessages *clitext.Messages, lang i18n.Language, asJSON bool) (string, error) {
	if asJSON {
		body, err := json.Marshal(r)
		return string(body), err
	}
	text := replyText(cliMessages, lang)
	if len(r.Routes) == 0 {
		return text.Text(clitext.HostRouteNone, nil), nil
	}
	lines := make([]string, 0, len(r.Routes)+1)
	for _, route := range r.Routes {
		lines = append(lines, text.Text(clitext.HostRouteRow, clitext.Params{
			clitext.ParamPreference: strconv.Itoa(route.Preference),
			clitext.ParamKind:       string(route.Kind),
			clitext.ParamTarget:     route.target(text),
		}))
	}
	if r.Authority != "" {
		lines = append(lines, text.Text(clitext.HostRouteAuthority, clitext.Params{clitext.ParamPin: r.Authority}))
	}
	return strings.Join(lines, "\n"), nil
}

func (r servedRoute) target(text *clitext.Translator) string {
	if r.Kind == routeSSH {
		return text.Text(clitext.HostRouteProxy, nil)
	}
	return strings.Join(r.Addresses, ", ")
}
