package agentcmd

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	paramAbout        = "about"
	paramNickname     = "nickname"
	paramBanner       = "banner"
	paramInheritImage = "inherit-image"
)

var (
	errBotNoImage   = localized.NewSentinel(clitext.HostErrBotNoImage, "agent has no picture for its bot")
	errBotImageRead = localized.NewSentinel(clitext.HostErrBotImageRead, "agent picture cannot be read")
	errNoBotDesk    = errors.New("gateway has no bot desk")
)

type botProfileInput struct {
	About    *string
	Nickname *string
	Banner   *gateway.Picture
	Inherit  *bool
}

func botProfileOf(input command.Input) (botProfileInput, error) {
	var profile botProfileInput
	if text, given := input.Lookup(paramAbout); given {
		about := strings.TrimSpace(text)
		profile.About = &about
	}
	if text, given := input.Lookup(paramNickname); given {
		nickname := strings.TrimSpace(text)
		profile.Nickname = &nickname
	}
	if path, given := input.Lookup(paramBanner); given {
		banner, err := bannerOf(path)
		if err != nil {
			return botProfileInput{}, err
		}
		profile.Banner = &banner
	}
	if text, given := input.Lookup(paramInheritImage); given {
		inherit, err := bots.ParseSwitch(paramInheritImage, text)
		if err != nil {
			return botProfileInput{}, err
		}
		profile.Inherit = &inherit
	}
	return profile, nil
}

func bannerOf(path string) (gateway.Picture, error) {
	if strings.TrimSpace(path) == "" {
		return gateway.Picture{}, nil
	}
	content, err := readPictureFile(path)
	if err != nil {
		return gateway.Picture{}, err
	}
	described, err := agent.DescribePicture(content)
	if err != nil {
		return gateway.Picture{}, err
	}
	return gateway.Picture{Data: content, Format: described.Format, Width: described.Width, Height: described.Height}, nil
}

func (p botProfileInput) touchesPlatform() bool {
	return p.About != nil || p.Nickname != nil || p.Banner != nil
}

func (p botProfileInput) inheritsOn() bool {
	return p.Inherit != nil && *p.Inherit
}

func (p botProfileInput) change() gateway.BotProfileChange {
	return gateway.BotProfileChange{About: p.About, Nickname: p.Nickname, Banner: p.Banner}
}

func inheritRule(on bool) botRuleChange {
	return func(rule *bots.Rule) { rule.InheritImage = on }
}

func (c commands) pushBotProfile(ctx context.Context, name, kind string, profile botProfileInput) error {
	change := profile.change()
	if profile.inheritsOn() {
		picture, err := c.botImage(ctx, name)
		if err != nil {
			return err
		}
		change.Image = &picture
	}
	if change == (gateway.BotProfileChange{}) {
		return nil
	}
	return c.writeBotProfile(ctx, name, kind, change)
}

func (c commands) writeBotProfile(ctx context.Context, name, kind string, change gateway.BotProfileChange) error {
	desk, hasDesk := c.deskOf(kind)
	if !hasDesk {
		return c.failure(errNoBotDesk, clitext.HostErrBotNoDesk, clitext.Params{clitext.ParamGateway: kind})
	}
	bounded, cancel := context.WithTimeout(ctx, c.BotWait)
	defer cancel()
	err := desk.WriteBotProfile(bounded, name, change)
	if err == nil {
		return nil
	}
	if errors.Is(err, gateway.ErrNoOwnBot) {
		return c.failure(err, clitext.HostErrBotNoOwnBot, clitext.Params{clitext.ParamName: name, clitext.ParamGateway: kind})
	}
	if errors.Is(err, gateway.ErrBotProfileRefused) {
		return c.failure(err, clitext.HostErrBotRefused, clitext.Params{clitext.ParamGateway: kind})
	}
	slog.Warn("bot profile not written", "agent", name, "gateway", kind, "err", err)
	return c.failure(err, clitext.HostErrBotPlatform, clitext.Params{clitext.ParamGateway: kind})
}

func (c commands) deskOf(kind string) (gateway.BotDesk, bool) {
	if c.BotDesk == nil {
		return nil, false
	}
	return c.BotDesk(kind)
}

func (c commands) botImage(ctx context.Context, name string) (gateway.Picture, error) {
	current, found := c.Agents.Agent(name)
	if !found || current.Avatar == "" {
		return gateway.Picture{}, errBotNoImage
	}
	content, err := c.avatarPicture(ctx, current.Avatar)
	if err != nil {
		slog.Warn("agent picture not read for bot", "agent", name, "err", err)
		return gateway.Picture{}, errBotImageRead
	}
	if current.AvatarFrame != nil {
		framed, renderErr := agent.RenderAvatarFrame(content, *current.AvatarFrame)
		if renderErr != nil {
			slog.Warn("agent picture not framed for bot", "agent", name, "err", renderErr)
			return gateway.Picture{}, errBotImageRead
		}
		content = framed
	}
	described, err := agent.DescribePicture(content)
	if err != nil {
		slog.Warn("agent picture not described for bot", "agent", name, "err", err)
		return gateway.Picture{}, errBotImageRead
	}
	return gateway.Picture{Data: content, Format: described.Format, Width: described.Width, Height: described.Height}, nil
}

func (c commands) followImage(ctx context.Context, name string) []string {
	gateways, err := c.Agents.BotGateways(name)
	if err != nil {
		slog.Warn("bot gateways not read for image", "agent", name, "err", err)
		return nil
	}
	var followers, missed []string
	for _, kind := range gateways {
		rule, ruleErr := c.Agents.BotRule(name, kind)
		if ruleErr != nil {
			slog.Warn("bot rule not read for image", "agent", name, "gateway", kind, "err", ruleErr)
			missed = append(missed, kind)
			continue
		}
		if rule.InheritImage {
			followers = append(followers, kind)
		}
	}
	if len(followers) == 0 {
		return missed
	}
	picture, pictureErr := c.botImage(ctx, name)
	if pictureErr != nil {
		return slices.Concat(missed, followers)
	}
	for _, kind := range followers {
		if writeErr := c.writeBotProfile(ctx, name, kind, gateway.BotProfileChange{Image: &picture}); writeErr != nil {
			missed = append(missed, kind)
		}
	}
	return missed
}

func (c commands) imageSaid(ctx context.Context, name string, key clitext.Key, params clitext.Params) contracts.Result {
	lines := []string{c.text(key, params)}
	for _, kind := range c.followImage(ctx, name) {
		lines = append(lines, c.text(clitext.HostBotImageNotFollowed, clitext.Params{clitext.ParamGateway: kind}))
	}
	return contracts.DataResult(strings.Join(lines, "\n"))
}
