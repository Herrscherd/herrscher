package host

import (
	"context"
	"errors"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const defaultsResource = contracts.Resource("approve")

const (
	nsGateway         = "gateway"
	verbGatewayList   = "list"
	verbDefaults      = "defaults"
	verbPlace         = "place"
	paramSurfaces     = "surfaces"
	paramAsk          = "ask"
	paramPlaceGateway = "gateway"
	paramPlaceProject = "project"
	surfaceApp        = "app"
	surfaceSeparator  = ","
	placeOn           = "on"
	placeOff          = "off"
)

type gatewayFamily struct {
	store    *state.State
	sessions *sessionTable
	boot     []string
}

type gatewayListing struct {
	Defaults gatewayDefaults `json:"defaults"`
	Gateways []gatewayRow    `json:"gateways"`
}

type gatewayDefaults struct {
	Surfaces []string `json:"surfaces"`
	Ask      string   `json:"ask"`
}

type gatewayRow struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Enabled     bool   `json:"enabled"`
}

func mountGatewayFamily(reg *cli.Registry, family gatewayFamily) error {
	node, err := family.node()
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func (f gatewayFamily) node() (command.FamilyNode, error) {
	var failures []error
	name := func(text string) command.Name { return cli.TreeName(text, &failures) }
	node := command.Family(
		name(nsGateway), contracts.RoleMember,
		command.Leaf(name(verbGatewayList), contracts.EffectRead, f.listRun).Role(contracts.RoleViewer),
		command.Leaf(name(verbDefaults), contracts.EffectAdmin, f.defaultsRun).Role(contracts.RoleOperator).Access(defaultsResource).
			ValueParam(paramSurfaces, clitext.CmdParamGatewayDefaultsSurfaces, false).
			ValueParam(paramAsk, clitext.CmdParamGatewayDefaultsAsk, false),
		command.Leaf(name(verbPlace), contracts.EffectAdmin, f.placeRun).Role(contracts.RoleOperator).Access(defaultsResource).
			ValueParam(paramPlaceGateway, clitext.CmdParamGatewayPlaceGateway, true).
			ValueParam(paramPlaceProject, clitext.CmdParamGatewayPlaceProject, true).
			ValueParam(string(noticeroute.StreamMessages), clitext.CmdParamGatewayPlaceMessages, false).
			ValueParam(string(noticeroute.StreamApprovals), clitext.CmdParamGatewayPlaceApprovals, false).
			ValueParam(string(noticeroute.StreamTurns), clitext.CmdParamGatewayPlaceTurns, false),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (f gatewayFamily) listRun(_ context.Context, _ command.Input) (contracts.Result, error) {
	return contracts.DataResult(f.listing()), nil
}

func (f gatewayFamily) defaultsRun(_ context.Context, input command.Input) (contracts.Result, error) {
	rawSurfaces, rawAsk := input.Get(paramSurfaces), input.Get(paramAsk)
	if rawSurfaces == "" && rawAsk == "" {
		return contracts.Result{}, f.refuse(clitext.HostFaultGatewayNothing, nil)
	}
	surfaces, ask, err := f.validatedDefaults(rawSurfaces, rawAsk)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := f.store.ChangeDefaultGateways(func(current state.GatewayDefaults) state.GatewayDefaults {
		if rawSurfaces != "" {
			current.Surfaces, current.Chosen = surfaces, true
		}
		if rawAsk != "" {
			current.Ask = ask
		}
		return current
	}); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(f.listing()), nil
}

func (f gatewayFamily) placeRun(_ context.Context, input command.Input) (contracts.Result, error) {
	surface := input.Get(paramPlaceGateway)
	plugged := kindsOf(f.sessions.gateways)
	if !slices.Contains(plugged, surface) {
		return contracts.Result{}, f.refuse(clitext.HostFaultGatewayUnknown, clitext.Params{clitext.ParamValue: surface, clitext.ParamAllowed: joinNames(plugged)})
	}
	settings, err := f.placeSettings(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if len(settings) == 0 {
		return contracts.Result{}, f.refuse(clitext.HostFaultPlaceNothing, nil)
	}
	place := noticeroute.Place{Surface: surface, Project: input.Get(paramPlaceProject)}
	if !f.linked(place) {
		return contracts.Result{}, f.refuse(clitext.HostFaultPlaceUnlinked, clitext.Params{clitext.ParamGateway: surface, clitext.ParamProject: place.Project})
	}
	if err := f.store.ChangePlaceRoutes(func(current noticeroute.Policy) noticeroute.Policy {
		return current.WithPlace(place, settings)
	}); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(f.listing()), nil
}

func (f gatewayFamily) placeSettings(input command.Input) ([]noticeroute.PlaceSetting, error) {
	var settings []noticeroute.PlaceSetting
	for _, stream := range noticeroute.Streams() {
		value, given := input.Lookup(string(stream))
		if !given {
			continue
		}
		if value != placeOn && value != placeOff {
			return nil, f.refuse(clitext.HostFaultPlaceValue, clitext.Params{clitext.ParamValue: value, clitext.ParamAllowed: placeOn + surfaceSeparator + placeOff})
		}
		settings = append(settings, noticeroute.PlaceSetting{Stream: stream, Receives: value == placeOn})
	}
	return settings, nil
}

func (f gatewayFamily) linked(place noticeroute.Place) bool {
	return slices.ContainsFunc(f.store.SnapshotSessions(), func(session state.Session) bool {
		return session.Project == place.Project && session.OpenedSalons()[place.Surface] != ""
	})
}

func (f gatewayFamily) validatedDefaults(rawSurfaces, rawAsk string) ([]string, noticeroute.Ask, error) {
	var surfaces []string
	if rawSurfaces != "" {
		chosen, err := f.parseSurfaces(rawSurfaces)
		if err != nil {
			return nil, "", err
		}
		surfaces = chosen
	}
	var ask noticeroute.Ask
	if rawAsk != "" {
		parsed, known := noticeroute.ParseAsk(rawAsk)
		if !known {
			return nil, "", f.refuse(clitext.HostFaultGatewayAsk, clitext.Params{clitext.ParamValue: rawAsk, clitext.ParamAllowed: joinNames(askNames())})
		}
		ask = parsed
	}
	return surfaces, ask, nil
}

func (f gatewayFamily) parseSurfaces(raw string) ([]string, error) {
	plugged := kindsOf(f.sessions.gateways)
	chosen := make([]string, 0)
	if raw == surfaceApp {
		return chosen, nil
	}
	for part := range strings.SplitSeq(raw, surfaceSeparator) {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			continue
		}
		if !slices.Contains(plugged, name) {
			return nil, f.refuse(clitext.HostFaultGatewayUnknown, clitext.Params{clitext.ParamValue: name, clitext.ParamAllowed: joinNames(plugged)})
		}
		if !slices.Contains(chosen, name) {
			chosen = append(chosen, name)
		}
	}
	return chosen, nil
}

func (f gatewayFamily) listing() gatewayListing {
	listing := gatewayListing{Defaults: f.defaults(), Gateways: []gatewayRow{}}
	for _, dep := range f.sessions.gateways {
		if dep.Gateway == nil {
			continue
		}
		manifest := dep.Gateway.Manifest()
		listing.Gateways = append(listing.Gateways, gatewayRow{Name: manifest.Kind, DisplayName: manifest.DisplayName, Enabled: true})
	}
	return listing
}

func (f gatewayFamily) defaults() gatewayDefaults {
	policy := f.store.NoticePolicy()
	return gatewayDefaults{Surfaces: f.surfaces(), Ask: string(policy.Ask)}
}

func (f gatewayFamily) surfaces() []string {
	return surfacesForNewSession(f.store, f.boot, kindsOf(f.sessions.gateways))
}

func (f gatewayFamily) refuse(key clitext.Key, params clitext.Params) error {
	return clitext.Refuse(f.sessions.messages, clitext.Refusal{Key: key, Params: clitext.Printable(params)})
}

func surfacesForNewSession(store *state.State, boot, plugged []string) []string {
	defaults := store.DefaultGateways()
	if !defaults.Chosen {
		return append([]string{}, boot...)
	}
	return pluggedOnly(defaults.Surfaces, plugged)
}

func pluggedOnly(names, plugged []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !slices.Contains(plugged, name) })
}

func joinNames(names []string) string {
	return strings.Join(names, ", ")
}

func askNames() []string {
	var names []string
	for _, ask := range noticeroute.Asks() {
		names = append(names, string(ask))
	}
	return names
}

func (l gatewayListing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	translator := messages.For(lang)
	lines := make([]string, 0, len(l.Gateways)+1)
	lines = append(lines, translator.Text(clitext.GatewayDefaultsLine, clitext.Params{
		clitext.ParamSurfaces: surfacesText(translator, l.Defaults.Surfaces),
		clitext.ParamAsk:      l.Defaults.Ask,
	}))
	for _, row := range l.Gateways {
		lines = append(lines, translator.Text(clitext.GatewayListRow, clitext.Params{clitext.ParamName: row.Name, clitext.ParamDisplay: row.DisplayName}))
	}
	return strings.Join(lines, "\n"), nil
}

func surfacesText(translator *clitext.Translator, surfaces []string) string {
	if len(surfaces) == 0 {
		return translator.Text(clitext.GatewayNone, nil)
	}
	return joinNames(surfaces)
}
