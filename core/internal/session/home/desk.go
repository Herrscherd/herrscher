package home

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// TextType is the type of a channel that holds one conversation.
const TextType = "text"

// Admin manages the channels of one gateway.
type Admin interface {
	Kind(ctx context.Context, id string) (string, error)
	CreateUnder(ctx context.Context, parentID, name string) (channelID string, err error)
	ForumPost(ctx context.Context, forumID, name, content string) (channelID string, err error)
	Archive(ctx context.Context, id string) error
	ChannelRef(id string) string
}

// Needs is what a Desk works with. Home and Terminal are nil when nothing manages their channels, and Gateways holds the admin of each running gateway kind.
type Needs struct {
	Messages *clitext.Messages
	Home     Admin
	HomeKind string
	Terminal Admin
	Gateways map[string]Admin
	Cut      func(kind string) bool
}

// Desk opens, names and tidies the conversations of the sessions.
type Desk struct {
	messages *clitext.Messages
	home     Admin
	homeKind string
	terminal Admin
	gateways map[string]Admin
	cut      func(kind string) bool
}

// New returns the desk of the given gateways.
func New(needs Needs) *Desk {
	return &Desk{messages: needs.Messages, home: needs.Home, homeKind: needs.HomeKind, terminal: needs.Terminal, gateways: needs.Gateways, cut: needs.Cut}
}

// Wish is where the author of a new session wants it to talk. Current is the home of the daemon, Under the home asked instead, and Adopted the existing conversation to talk in.
type Wish struct {
	Current  Ref
	Under    string
	Adopted  string
	Terminal bool
}

// Place is where a new session talks: under Home, or in the conversation it adopts.
type Place struct {
	Home    Ref
	Adopted string
	admin   Admin
	cut     bool
}

// ServedByChat reports whether a chat gateway serves the place: every adopted conversation has one, and a home has one or not, unless its gateway is switched off.
func (p Place) ServedByChat() bool {
	return p.Adopted != "" || (!p.cut && KindOf(p.Home.Type).HasChatGateway())
}

// Announced reports whether a running gateway can announce the session there.
func (p Place) Announced() bool { return p.admin != nil }

// Shown returns how the gateway of the place refers to channelID.
func (p Place) Shown(channelID string) string { return shownBy(p.admin, channelID) }

// Choose returns the place wish asks for, creating nothing.
func (d *Desk) Choose(ctx context.Context, wish Wish) (Place, error) {
	place := Place{Home: wish.Current, Adopted: wish.Adopted, admin: d.home}
	if wish.Terminal {
		place.Home, place.admin = TerminalRef(), d.terminal
	}
	if wish.Under == "" {
		if wish.Terminal && place.admin == nil {
			return Place{}, ErrNoChannelAdmin
		}
		if !wish.Terminal && wish.Adopted == "" && d.switchedOff(d.homeKind) {
			place.admin, place.cut = nil, true
		}
		return place, nil
	}
	switch {
	case wish.Adopted != "":
		return Place{}, ErrConflictingChannel
	case wish.Terminal:
		return Place{}, ErrConflictingPlacement
	case place.admin == nil:
		return Place{}, ErrNoChannelAdmin
	case d.switchedOff(d.homeKind):
		return Place{}, &GatewayCutError{Gateway: d.homeKind}
	}
	under, err := inspect(ctx, place.admin, wish.Under)
	if err != nil {
		return Place{}, err
	}
	place.Home = under
	return place, nil
}

// AnnouncedBy returns place served by the gateways its session follows. An adopted conversation of one gateway is announced and named through that gateway, never through the one of the home, and is not announced when that gateway is not running. It is refused when that gateway is switched off.
func (d *Desk) AnnouncedBy(place Place, gateways []string) (Place, error) {
	if place.Adopted == "" {
		return place, nil
	}
	if len(gateways) == 1 && d.switchedOff(gateways[0]) {
		return Place{}, &GatewayCutError{Gateway: gateways[0]}
	}
	if admin, routed := d.route(false, gateways); routed {
		place.admin = admin
	}
	return place, nil
}

// Opened is the conversation of a new session. Owned tells it was opened for it.
type Opened struct {
	Channel string
	Type    string
	Owned   bool
}

// Open opens the conversation of a new session at place, whose first words are in lang. An adopted conversation is taken as it is.
func (d *Desk) Open(ctx context.Context, place Place, title string, lang i18n.Language) (Opened, error) {
	if place.cut {
		return Opened{}, nil
	}
	if place.Adopted != "" {
		return Opened{Channel: place.Adopted, Type: TextType}, nil
	}
	if place.admin == nil {
		return Opened{}, ErrNoChannelAdmin
	}
	return d.openUnder(ctx, place.admin, place.Home, title, lang)
}

func (d *Desk) openUnder(ctx context.Context, admin Admin, under Ref, title string, lang i18n.Language) (Opened, error) {
	switch kind := KindOf(under.Type); {
	case kind.OpensChannels():
		channel, err := admin.CreateUnder(ctx, under.ID, title)
		if err != nil {
			return Opened{}, &gatewayError{cause: err, key: clitext.HostErrCreateChannel}
		}
		return Opened{Channel: channel, Type: TextType, Owned: true}, nil
	case kind.PostsToForum():
		channel, err := admin.ForumPost(ctx, under.ID, title, d.messages.For(lang).Text(clitext.HostSessionStartedPost, clitext.Params{clitext.ParamName: title}))
		if err != nil {
			return Opened{}, &gatewayError{cause: err, key: clitext.HostErrCreateForumPost}
		}
		return Opened{Channel: channel, Type: under.Type, Owned: true}, nil
	default:
		return Opened{}, &UnsupportedTypeError{Type: under.Type}
	}
}

// OpenSalon opens a conversation of the gateway kind under one of its homes, and returns its id.
func (d *Desk) OpenSalon(ctx context.Context, kind, under, title string, lang i18n.Language) (string, error) {
	admin := d.gateways[kind]
	if admin == nil {
		return "", ErrNoChannelAdmin
	}
	if d.switchedOff(kind) {
		return "", &GatewayCutError{Gateway: kind}
	}
	place, err := inspect(ctx, admin, under)
	if err != nil {
		return "", err
	}
	opened, err := d.openUnder(ctx, admin, place, title, lang)
	return opened.Channel, err
}

// DiscardSalon archives a conversation of the gateway kind.
func (d *Desk) DiscardSalon(ctx context.Context, kind, channelID string) error {
	admin := d.gateways[kind]
	if admin == nil {
		return ErrNoChannelAdmin
	}
	return admin.Archive(ctx, channelID)
}

// CheckSalon reports whether the gateway kind has a conversation channelID, creating nothing.
func (d *Desk) CheckSalon(ctx context.Context, kind, channelID string) error {
	admin := d.gateways[kind]
	if admin == nil {
		return ErrNoChannelAdmin
	}
	channelKind, err := admin.Kind(ctx, channelID)
	if err != nil {
		return &gatewayError{cause: err, key: clitext.HostErrInspectChannel}
	}
	if KindOf(channelKind).CanBeHome() {
		return ErrSalonNotText
	}
	return nil
}

// Conversation is where a recorded session talks. Owned tells its channel was opened for it, and Salons holds the conversations opened for it on other gateways.
type Conversation struct {
	Channel  string
	Owned    bool
	Gateways []string
	Salons   map[string]string
}

// Shown returns how the gateway that holds the channel of a session refers to it.
func (d *Desk) Shown(talk Conversation) string {
	return shownBy(d.adminOf(talk), talk.Channel)
}

// Tidy archives the conversations opened for a session and returns why each remaining one is left open.
func (d *Desk) Tidy(ctx context.Context, talk Conversation) []error {
	var left []error
	for _, kind := range slices.Sorted(maps.Keys(talk.Salons)) {
		if err := d.DiscardSalon(ctx, kind, talk.Salons[kind]); err != nil {
			left = append(left, err)
		}
	}
	if !talk.Owned {
		return left
	}
	admin := d.adminOf(talk)
	if admin == nil {
		return append(left, ErrNoChannelAdmin)
	}
	if err := admin.Archive(ctx, talk.Channel); err != nil {
		left = append(left, err)
	}
	return left
}

func (d *Desk) adminOf(talk Conversation) Admin {
	if d.terminal != nil && strings.HasPrefix(talk.Channel, TerminalPrefix) {
		return d.terminal
	}
	if admin, routed := d.route(talk.Owned, talk.Gateways); routed {
		return admin
	}
	return d.home
}

func (d *Desk) switchedOff(kind string) bool {
	return d.cut != nil && kind != "" && d.cut(kind)
}

func (d *Desk) route(owned bool, gateways []string) (Admin, bool) {
	if owned || len(gateways) != 1 || d.gateways == nil {
		return nil, false
	}
	return d.gateways[gateways[0]], true
}

func inspect(ctx context.Context, admin Admin, under string) (Ref, error) {
	kind, err := admin.Kind(ctx, under)
	if err != nil {
		return Ref{}, &gatewayError{cause: err, key: clitext.HostErrInspectChannel}
	}
	if !KindOf(kind).CanBeHome() {
		return Ref{}, &ChannelKindError{Channel: under, Kind: kind}
	}
	return Ref{ID: under, Type: kind}, nil
}

func shownBy(admin Admin, channelID string) string {
	if admin == nil {
		return channelID
	}
	return admin.ChannelRef(channelID)
}
