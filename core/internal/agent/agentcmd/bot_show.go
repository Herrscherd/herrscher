package agentcmd

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
)

const botStoreVault = "vault"

// BotCredential is what the daemon knows of the bot token of an agent on a gateway: its masked form, and whether the vault holds it.
type BotCredential struct {
	Masked string
	Vault  bool
}

type botShowView struct {
	Gateway     string              `json:"gateway"`
	Handle      string              `json:"handle,omitempty"`
	Server      string              `json:"server,omitempty"`
	Active      bool                `json:"active"`
	Partial     bool                `json:"partial"`
	ConnectedAt string              `json:"connectedAt,omitempty"`
	LatencyMs   *int64              `json:"latencyMs,omitempty"`
	Profile     *botShowProfile     `json:"profile,omitempty"`
	Presence    *botShowPresence    `json:"presence,omitempty"`
	Application *botShowApplication `json:"application,omitempty"`
	Access      botShowAccess       `json:"access"`
	Places      []botShowPlace      `json:"places,omitempty"`
	Commands    *botShowCommands    `json:"commands,omitempty"`
	Limits      botShowLimits       `json:"limits"`
	Permissions []botShowPermission `json:"permissions,omitempty"`
	Events      []botShowEvent      `json:"events,omitempty"`
}

type botShowProfile struct {
	About         string         `json:"about,omitempty"`
	Nickname      string         `json:"nickname,omitempty"`
	Banner        *botShowBanner `json:"banner,omitempty"`
	InheritsImage bool           `json:"inheritsImage"`
	InheritsName  bool           `json:"inheritsName"`
}

type botShowBanner struct {
	Data   []byte `json:"data"`
	Format string `json:"format"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type botShowPresence struct {
	Status       string          `json:"status,omitempty"`
	Activity     string          `json:"activity,omitempty"`
	ActivityText string          `json:"activityText,omitempty"`
	ShowsSession bool            `json:"showsSession,omitempty"`
	Session      string          `json:"session,omitempty"`
	Statuses     []botShowStatus `json:"statuses,omitempty"`
	Activities   []botShowOption `json:"activities,omitempty"`
}

type botShowStatus struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Tone  string `json:"tone"`
}

type botShowOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type botShowApplication struct {
	ID        string          `json:"id,omitempty"`
	Token     string          `json:"token,omitempty"`
	Store     string          `json:"store,omitempty"`
	InviteURL string          `json:"inviteUrl,omitempty"`
	Intents   []botShowIntent `json:"intents,omitempty"`
}

type botShowIntent struct {
	Name    string `json:"name"`
	Granted bool   `json:"granted"`
}

type botShowAccess struct {
	Unknown    string            `json:"unknown"`
	Roles      []string          `json:"roles,omitempty"`
	RolesScope string            `json:"rolesScope,omitempty"`
	Approvers  []botShowApprover `json:"approvers,omitempty"`
}

type botShowPlace struct {
	Name    string `json:"name"`
	Trigger string `json:"trigger"`
	Who     string `json:"who,omitempty"`
	Reply   string `json:"reply"`
	Answers bool   `json:"answers"`
}

type botShowCommands struct {
	Registered bool             `json:"registered"`
	Items      []botShowCommand `json:"items,omitempty"`
}

type botShowCommand struct {
	Name        string        `json:"name"`
	Description []botShowText `json:"description,omitempty"`
}

type botShowText struct {
	Text string `json:"text"`
	Kind string `json:"kind"`
}

type botShowLimits struct {
	PerMinute     *int `json:"perMinute,omitempty"`
	MessageLength int  `json:"messageLength,omitempty"`
}

type botShowPermission struct {
	Name        string `json:"name"`
	Granted     bool   `json:"granted"`
	Consequence string `json:"consequence"`
}

type botShowEvent struct {
	At    string        `json:"at"`
	Parts []botShowText `json:"parts"`
}

func (c commands) showBot(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	kind, _ := input.Lookup(paramGateway)
	kind = strings.TrimSpace(kind)
	if gatewayErr := c.Agents.KnownBotGateway(kind); gatewayErr != nil {
		return contracts.Result{}, c.botRefused(gatewayErr)
	}
	rule, err := c.Agents.BotRule(name, kind)
	if err != nil {
		return contracts.Result{}, err
	}
	view := newBotShowView(kind, &rule)
	view.fillSession(c.RunningSession.Designation(name, kind), rule.ShowSession)
	c.showCredential(ctx, name, kind, &view)
	c.fillApprovers(&view)
	c.readPlatform(ctx, name, kind, &view)
	return rendered(view, c.botShowText(name, &view)), nil
}

func newBotShowView(kind string, rule *bots.Rule) botShowView {
	return botShowView{
		Gateway:  kind,
		Active:   rule.Active,
		Access:   botShowAccess{Unknown: rule.Unknown.String()},
		Profile:  &botShowProfile{InheritsImage: rule.InheritImage, InheritsName: rule.InheritName},
		Presence: presenceOfRule(rule),
		Limits:   botShowLimits{PerMinute: limitOrNil(rule.PerMinute)},
	}
}

func presenceOfRule(rule *bots.Rule) *botShowPresence {
	if rule.Status == "" && rule.Activity == "" && rule.ActivityText == "" {
		return nil
	}
	return &botShowPresence{Status: rule.Status, Activity: rule.Activity, ActivityText: rule.ActivityText}
}

func (c commands) showCredential(ctx context.Context, name, kind string, view *botShowView) {
	if c.BotCredential == nil {
		return
	}
	credential, held := c.BotCredential(ctx, name, kind)
	if !held {
		return
	}
	view.Application = &botShowApplication{Token: credential.Masked}
	if credential.Vault {
		view.Application.Store = botStoreVault
	}
}

func (c commands) readPlatform(ctx context.Context, name, kind string, view *botShowView) {
	if c.BotDesk == nil {
		return
	}
	desk, hasDesk := c.BotDesk(kind)
	if !hasDesk {
		return
	}
	bounded, cancel := context.WithTimeout(ctx, c.BotWait)
	defer cancel()
	standing, err := desk.BotStanding(bounded, name, c.Language())
	if errors.Is(err, gateway.ErrNoOwnBot) {
		return
	}
	if err != nil {
		slog.Warn("bot standing not read", "agent", name, "gateway", kind, "err", err)
		view.Partial = true
		return
	}
	view.fillPlatform(&standing)
	c.fillRoles(&standing, view)
}

func (v *botShowView) fillPlatform(standing *gateway.BotStanding) {
	v.Partial = standing.Partial
	v.Handle = standing.Handle
	v.Server = standing.Server
	v.ConnectedAt = formatInstant(standing.ConnectedAt)
	v.LatencyMs = latencyOrNil(standing.Latency)
	v.Profile = profileOf(&standing.Profile, *v.Profile)
	v.fillPresence(standing)
	v.fillApplication(&standing.Application)
	v.Places = placesOf(standing.Places)
	v.Commands = commandsOf(&standing.Commands)
	v.Limits.MessageLength = standing.Limits.Message
	v.Permissions = permissionsOf(standing.Permissions)
	v.Events = eventsOf(standing.Events)
}

func (v *botShowView) fillApplication(application *gateway.BotApplication) {
	if v.Application == nil {
		v.Application = &botShowApplication{}
	}
	v.Application.ID = application.ID
	v.Application.InviteURL = application.InviteURL
	v.Application.Intents = intentsOf(application.Intents)
}

func formatInstant(instant time.Time) string {
	if instant.IsZero() {
		return ""
	}
	return instant.Format(time.RFC3339)
}

func latencyOrNil(latency time.Duration) *int64 {
	if latency == 0 {
		return nil
	}
	milliseconds := latency.Milliseconds()
	return &milliseconds
}

func profileOf(profile *gateway.BotProfile, inherits botShowProfile) *botShowProfile {
	view := &botShowProfile{About: profile.About, Nickname: profile.Nickname, InheritsImage: inherits.InheritsImage, InheritsName: inherits.InheritsName}
	if len(profile.Banner.Data) > 0 {
		view.Banner = &botShowBanner{Data: profile.Banner.Data, Format: profile.Banner.Format, Width: profile.Banner.Width, Height: profile.Banner.Height}
	}
	return view
}

func (v *botShowView) fillSession(designation string, showing bool) {
	if designation == "" && !showing {
		return
	}
	if v.Presence == nil {
		v.Presence = &botShowPresence{}
	}
	v.Presence.ShowsSession = showing
	v.Presence.Session = designation
}

func (v *botShowView) fillPresence(standing *gateway.BotStanding) {
	if v.Presence == nil {
		v.Presence = &botShowPresence{}
	}
	v.Presence.Statuses = statusesOf(standing.Statuses)
	v.Presence.Activities = activitiesOf(standing.Activities)
}

func statusesOf(statuses []gateway.BotStatus) []botShowStatus {
	views := make([]botShowStatus, 0, len(statuses))
	for index := range statuses {
		status := &statuses[index]
		views = append(views, botShowStatus{Value: status.Value, Label: status.Label, Tone: string(status.Tone)})
	}
	return views
}

func activitiesOf(options []gateway.BotOption) []botShowOption {
	views := make([]botShowOption, 0, len(options))
	for index := range options {
		views = append(views, botShowOption{Value: options[index].Value, Label: options[index].Label})
	}
	return views
}

func intentsOf(intents []gateway.BotIntent) []botShowIntent {
	views := make([]botShowIntent, 0, len(intents))
	for index := range intents {
		views = append(views, botShowIntent{Name: intents[index].Name, Granted: intents[index].Granted})
	}
	return views
}

func placesOf(places []gateway.BotPlace) []botShowPlace {
	views := make([]botShowPlace, 0, len(places))
	for index := range places {
		place := &places[index]
		views = append(views, botShowPlace{Name: place.Name, Trigger: place.Trigger, Who: place.Who, Reply: place.Reply, Answers: place.Answers})
	}
	return views
}

func commandsOf(listed *gateway.BotCommands) *botShowCommands {
	items := make([]botShowCommand, 0, len(listed.Items))
	for index := range listed.Items {
		item := &listed.Items[index]
		items = append(items, botShowCommand{Name: item.Name, Description: textsOf(item.Description)})
	}
	return &botShowCommands{Registered: listed.Registered, Items: items}
}

func textsOf(texts []gateway.BotText) []botShowText {
	views := make([]botShowText, 0, len(texts))
	for index := range texts {
		views = append(views, botShowText{Text: texts[index].Text, Kind: texts[index].Kind.String()})
	}
	return views
}

func permissionsOf(permissions []gateway.BotPermission) []botShowPermission {
	views := make([]botShowPermission, 0, len(permissions))
	for index := range permissions {
		permission := &permissions[index]
		views = append(views, botShowPermission{Name: permission.Name, Granted: permission.Granted, Consequence: permission.Consequence})
	}
	return views
}

func eventsOf(events []gateway.BotEvent) []botShowEvent {
	views := make([]botShowEvent, 0, len(events))
	for index := range events {
		event := &events[index]
		views = append(views, botShowEvent{At: formatInstant(event.At), Parts: textsOf(event.Text)})
	}
	return views
}

func (c commands) botShowText(name string, view *botShowView) string {
	var stateKey clitext.Key = clitext.HostBotStatePaused
	if view.Active {
		stateKey = clitext.HostBotStateActive
	}
	var key clitext.Key = clitext.HostBotShow
	if view.Partial {
		key = clitext.HostBotShowPartial
	}
	return c.text(key, clitext.Params{
		clitext.ParamName:    name,
		clitext.ParamGateway: view.Gateway,
		clitext.ParamState:   c.text(stateKey, nil),
	})
}
