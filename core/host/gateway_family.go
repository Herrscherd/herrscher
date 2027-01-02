package host

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
)

const defaultsResource = contracts.Resource("approve")

const (
	nsGateway         = "gateway"
	verbGatewayList   = "list"
	verbDefaults      = "defaults"
	verbPlace         = "place"
	verbSet           = "set"
	verbGatewayAllow  = "allow"
	verbGatewayAccess = "access"
	paramAllowGateway = "gateway"
	paramAllowChat    = "chat"
	chatReadWait      = 5 * time.Second
	listingHeadLines  = 2
	paramSetName      = "name"
	paramSetEnabled   = "enabled"
	paramSurfaces     = "surfaces"
	paramAsk          = "ask"
	paramPlaceGateway = "gateway"
	paramPlaceProject = "project"
	surfaceApp        = "app"
	surfaceSeparator  = ","
	placeOn           = "on"
	placeOff          = "off"
	tokenHintPrefix   = 4
	tokenHintMinimum  = 16
	tokenHintMask     = "…"
)

type gatewayFamily struct {
	store    *state.State
	sessions *sessionTable
	boot     []string
	plugins  *settings.Plugins
	chatWait time.Duration
	access   *devicelink.Access
	missing  []InstallableGateway
}

// InstallableGateway is a chat gateway that plugin add can compile into this host.
type InstallableGateway struct {
	Name        string `json:"name"`
	Module      string `json:"module"`
	DisplayName string `json:"displayName,omitempty"`
}

type gatewayListing struct {
	Defaults    gatewayDefaults      `json:"defaults"`
	Gateways    []gatewayRow         `json:"gateways"`
	Installable []InstallableGateway `json:"installable,omitempty"`
	Access      *gatewayAccess       `json:"access,omitempty"`
}

type gatewayAccess struct {
	Enabled bool   `json:"enabled"`
	Network string `json:"network,omitempty"`
	Address string `json:"address,omitempty"`
}

type gatewayDefaults struct {
	Surfaces []string `json:"surfaces"`
	Ask      string   `json:"ask"`
}

type gatewayRow struct {
	Name        string                 `json:"name"`
	DisplayName string                 `json:"displayName"`
	Enabled     bool                   `json:"enabled"`
	Places      []gatewayPlace         `json:"places"`
	Receives    []noticeroute.Delivery `json:"receives"`
	Chats       *[]gatewayChat         `json:"chats,omitempty"`
	Token       *gatewayToken          `json:"token,omitempty"`
}

type gatewayChat struct {
	ID     string `json:"id"`
	Title  string `json:"title,omitempty"`
	Shared bool   `json:"shared"`
}

type gatewayPlace struct {
	Project   string `json:"project"`
	Messages  bool   `json:"messages"`
	Approvals bool   `json:"approvals"`
	Turns     bool   `json:"turns"`
}

type gatewayToken struct {
	Hint  string `json:"hint"`
	Store string `json:"store"`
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
		command.Leaf(name(verbSet), contracts.EffectAdmin, f.setRun).Role(contracts.RoleOperator).Access(defaultsResource).
			ValueParam(paramSetName, clitext.CmdParamGatewaySetName, true).
			ValueParam(paramSetEnabled, clitext.CmdParamGatewaySetEnabled, true),
		command.Leaf(name(verbGatewayAllow), contracts.EffectAdmin, f.allowRun).Role(contracts.RoleOperator).Access(defaultsResource).
			ValueParam(paramAllowGateway, clitext.CmdParamGatewayAllowGateway, true).
			ValueParam(paramAllowChat, clitext.CmdParamGatewayAllowChat, true),
		command.Leaf(name(verbGatewayAccess), contracts.EffectAdmin, f.accessRun).Role(contracts.RoleOperator).Access(defaultsResource).
			ValueParam(paramSetEnabled, clitext.CmdParamGatewayAccessEnabled, true),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (f gatewayFamily) listRun(ctx context.Context, _ command.Input) (contracts.Result, error) {
	listing, err := f.listing(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(listing), nil
}

func (f gatewayFamily) defaultsRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	rawSurfaces, rawAsk := input.Get(paramSurfaces), input.Get(paramAsk)
	if rawSurfaces == "" && rawAsk == "" {
		return contracts.Result{}, f.refuse(clitext.HostFaultGatewayNothing, nil)
	}
	surfaces, ask, err := f.validatedDefaults(rawSurfaces, rawAsk)
	if err != nil {
		return contracts.Result{}, err
	}
	err = f.store.ChangeDefaultGateways(func(current state.GatewayDefaults) state.GatewayDefaults {
		if rawSurfaces != "" {
			current.Surfaces, current.Chosen = surfaces, true
		}
		if rawAsk != "" {
			current.Ask = ask
		}
		return current
	})
	if err != nil {
		return contracts.Result{}, err
	}
	listing, err := f.listing(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(listing), nil
}

func (f gatewayFamily) placeRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	surface := input.Get(paramPlaceGateway)
	plugged := kindsOf(f.sessions.gateways)
	if !slices.Contains(plugged, surface) {
		return contracts.Result{}, f.refuse(clitext.HostFaultGatewayUnknown, clitext.Params{clitext.ParamValue: surface, clitext.ParamAllowed: joinNames(plugged)})
	}
	streams, err := f.placeSettings(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if len(streams) == 0 {
		return contracts.Result{}, f.refuse(clitext.HostFaultPlaceNothing, nil)
	}
	place := noticeroute.Place{Surface: surface, Project: input.Get(paramPlaceProject)}
	if !f.linked(place) {
		return contracts.Result{}, f.refuse(clitext.HostFaultPlaceUnlinked, clitext.Params{clitext.ParamGateway: surface, clitext.ParamProject: place.Project})
	}
	err = f.store.ChangePlaceRoutes(func(current noticeroute.Policy) noticeroute.Policy {
		return current.WithPlace(place, streams)
	})
	if err != nil {
		return contracts.Result{}, err
	}
	listing, err := f.listing(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(listing), nil
}

func (f gatewayFamily) setRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	kind := input.Get(paramSetName)
	plugged := kindsOf(f.sessions.gateways)
	if !slices.Contains(plugged, kind) {
		return contracts.Result{}, f.refuse(clitext.HostFaultGatewayUnknown, clitext.Params{clitext.ParamValue: kind, clitext.ParamAllowed: joinNames(plugged)})
	}
	value := input.Get(paramSetEnabled)
	if value != placeOn && value != placeOff {
		return contracts.Result{}, f.refuse(clitext.HostFaultGatewaySetValue, clitext.Params{clitext.ParamValue: value, clitext.ParamAllowed: placeOn + surfaceSeparator + placeOff})
	}
	if err := f.store.ChangeGatewayEnabled(kind, value == placeOn); err != nil {
		return contracts.Result{}, err
	}
	f.sessions.rebindAll(f.store)
	listing, err := f.listing(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(listing), nil
}

func (f gatewayFamily) allowRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	kind := input.Get(paramAllowGateway)
	plugged := kindsOf(f.sessions.gateways)
	if !slices.Contains(plugged, kind) {
		return contracts.Result{}, f.refuse(clitext.HostFaultGatewayUnknown, clitext.Params{clitext.ParamValue: kind, clitext.ParamAllowed: joinNames(plugged)})
	}
	chat := input.Get(paramAllowChat)
	admitting, ok := gateway.ChatGateOf(f.gatewayOf(kind))
	if !ok {
		return contracts.Result{}, f.refuse(clitext.HostFaultGatewayNoChats, clitext.Params{clitext.ParamGateway: kind})
	}
	err := admitting.AdmitChat(ctx, chat, f.keepSetting(ctx, kind))
	if errors.Is(err, gateway.ErrChatRefused) {
		return contracts.Result{}, f.refuse(clitext.HostFaultChatRefused, clitext.Params{clitext.ParamChat: chat})
	}
	if err != nil {
		return contracts.Result{}, err
	}
	listing, err := f.listing(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(listing), nil
}

func (f gatewayFamily) accessRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	value := input.Get(paramSetEnabled)
	if value != placeOn && value != placeOff {
		return contracts.Result{}, f.refuse(clitext.HostFaultGatewaySetValue, clitext.Params{clitext.ParamValue: value, clitext.ParamAllowed: placeOn + surfaceSeparator + placeOff})
	}
	if err := f.access.Set(ctx, value == placeOn); err != nil {
		return contracts.Result{}, err
	}
	listing, err := f.listing(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(listing), nil
}

func (f gatewayFamily) gatewayOf(kind string) gateway.Gateway {
	for _, dep := range f.sessions.gateways {
		if dep.Gateway != nil && dep.Gateway.Manifest().Kind == kind {
			return dep.Gateway
		}
	}
	return nil
}

func (f gatewayFamily) keepSetting(ctx context.Context, kind string) gateway.KeepSetting {
	return func(key, value string) error {
		_, err := f.plugins.Store(ctx, kind, key, value)
		return err
	}
}

func (f gatewayFamily) placeSettings(input command.Input) ([]noticeroute.PlaceSetting, error) {
	var chosen []noticeroute.PlaceSetting
	for _, stream := range noticeroute.Streams() {
		value, given := input.Lookup(string(stream))
		if !given {
			continue
		}
		if value != placeOn && value != placeOff {
			return nil, f.refuse(clitext.HostFaultPlaceValue, clitext.Params{clitext.ParamValue: value, clitext.ParamAllowed: placeOn + surfaceSeparator + placeOff})
		}
		chosen = append(chosen, noticeroute.PlaceSetting{Stream: stream, Receives: value == placeOn})
	}
	return chosen, nil
}

func (f gatewayFamily) linked(place noticeroute.Place) bool {
	if _, cut := f.store.NoticePolicy().Cut[place]; cut {
		return true
	}
	return slices.ContainsFunc(f.store.SnapshotSessions(), func(session state.Session) bool {
		return session.Project == place.Project && session.ReachesSurface(place.Surface)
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

func (f gatewayFamily) listing(ctx context.Context) (gatewayListing, error) {
	principal := authz.PrincipalFrom(ctx)
	people := accessview.Of(f.store)
	operator, err := people.Operates(principal)
	if err != nil {
		return gatewayListing{}, err
	}
	person := people.Acting(principal)
	policy := f.store.NoticePolicy()
	listing := gatewayListing{Defaults: f.defaults(), Gateways: []gatewayRow{}}
	if operator {
		listing.Installable = f.missing
	}
	if operator && f.access != nil {
		listing.Access = accessRowOf(f.access.Status())
	}
	for _, dep := range f.sessions.gateways {
		if dep.Gateway == nil {
			continue
		}
		listing.Gateways = append(listing.Gateways, f.rowOf(ctx, dep.Gateway, policy, operator, person))
	}
	return listing, nil
}

func (f gatewayFamily) rowOf(ctx context.Context, surface gateway.Gateway, policy noticeroute.Policy, operator bool, person string) gatewayRow {
	manifest := surface.Manifest()
	enabled := f.store.GatewayEnabled(manifest.Kind)
	row := gatewayRow{
		Name:        manifest.Kind,
		DisplayName: manifest.DisplayName,
		Enabled:     enabled,
		Places:      f.placesOf(manifest.Kind, policy, operator, person),
		Receives:    policy.Receives(manifest.Kind, enabled),
	}
	if operator {
		row.Token = f.tokenOf(ctx, manifest.Kind)
		row.Chats = f.chatsOf(ctx, surface)
	}
	return row
}

func accessRowOf(status devicelink.Status) *gatewayAccess {
	if !status.Configured {
		return nil
	}
	row := gatewayAccess{Enabled: status.Enabled, Address: status.Listen}
	if route, open := status.Best(); open {
		row.Network, row.Address = route.Network(), route.Addresses[0]
	}
	return &row
}

func (f gatewayFamily) chatsOf(ctx context.Context, surface gateway.Gateway) *[]gatewayChat {
	gate, ok := gateway.ChatGateOf(surface)
	if !ok {
		return nil
	}
	readCtx, cancel := context.WithTimeout(ctx, f.chatWait)
	defer cancel()
	chats, err := gate.AdmittedChats(readCtx)
	if err != nil {
		slog.Warn("gateway chats not read, the list leaves them out", "gateway", surface.Manifest().Kind, "err", err)
		return nil
	}
	listed := make([]gatewayChat, 0, len(chats))
	for _, chat := range chats {
		listed = append(listed, gatewayChat{ID: chat.ID, Title: chat.Title, Shared: chat.Shared})
	}
	return &listed
}

func (f gatewayFamily) placesOf(surface string, policy noticeroute.Policy, operator bool, person string) []gatewayPlace {
	projects := make(map[string]bool)
	sessions := f.store.SnapshotSessions()
	for index := range sessions {
		session := &sessions[index]
		if session.Project != "" && session.ReachesSurface(surface) {
			projects[session.Project] = true
		}
	}
	for place := range policy.Cut {
		if place.Surface == surface {
			projects[place.Project] = true
		}
	}
	places := make([]gatewayPlace, 0, len(projects))
	for _, project := range slices.Sorted(maps.Keys(projects)) {
		if !operator && !f.store.ProjectVisibleTo(project, person) {
			continue
		}
		cut := policy.Cut[noticeroute.Place{Surface: surface, Project: project}]
		places = append(places, gatewayPlace{
			Project:   project,
			Messages:  !slices.Contains(cut, noticeroute.StreamMessages),
			Approvals: !slices.Contains(cut, noticeroute.StreamApprovals),
			Turns:     !slices.Contains(cut, noticeroute.StreamTurns),
		})
	}
	return places
}

func (f gatewayFamily) tokenOf(ctx context.Context, kind string) *gatewayToken {
	token, set, err := f.plugins.Token(ctx, kind)
	if err != nil {
		slog.Warn("gateway token not read, the list leaves it out", "gateway", kind, "err", err)
		return nil
	}
	if !set {
		return nil
	}
	return &gatewayToken{Hint: maskedToken(token, tokenHintMask), Store: connection.KeyStoreVault}
}

func maskedToken(token, mask string) string {
	if len(token) < tokenHintMinimum {
		return mask
	}
	return token[:tokenHintPrefix] + mask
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
	lines := make([]string, 0, len(l.Gateways)+len(l.Installable)+listingHeadLines)
	lines = append(lines, translator.Text(clitext.GatewayDefaultsLine, clitext.Params{
		clitext.ParamSurfaces: surfacesText(translator, l.Defaults.Surfaces),
		clitext.ParamAsk:      l.Defaults.Ask,
	}))
	if l.Access != nil {
		lines = append(lines, l.Access.text(translator))
	}
	for _, row := range l.Gateways {
		lines = append(lines, translator.Text(clitext.GatewayListRow, clitext.Params{clitext.ParamName: row.Name, clitext.ParamDisplay: row.DisplayName}))
	}
	for _, missing := range l.Installable {
		lines = append(lines, translator.Text(clitext.GatewayInstallRow, clitext.Params{clitext.ParamName: missing.Name, clitext.ParamModule: missing.Module}))
	}
	return strings.Join(lines, "\n"), nil
}

func (a gatewayAccess) text(translator *clitext.Translator) string {
	if !a.Enabled {
		return translator.Text(clitext.GatewayAccessClosed, nil)
	}
	return translator.Text(clitext.GatewayAccessOpen, clitext.Params{clitext.ParamAddress: a.Address})
}

func surfacesText(translator *clitext.Translator, surfaces []string) string {
	if len(surfaces) == 0 {
		return translator.Text(clitext.GatewayNone, nil)
	}
	return joinNames(surfaces)
}
