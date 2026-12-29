package sessioncmd

import (
	"context"
	"encoding/json"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/following"
	"github.com/Herrscherd/herrscher/core/internal/slug"
)

const (
	verbFollow     = "follow"
	verbUnfollow   = "unfollow"
	verbAdoptSalon = "adopt-salon"

	paramGateway     = "gateway"
	paramFollowMode  = "mode"
	paramFollowLevel = "level"
	paramSalon       = "salon"

	appliesLive      = "live"
	appliesNextStart = "next-start"
)

// Followers changes which gateways follow a session.
type Followers interface {
	Follow(ctx context.Context, asked following.Request) (following.Outcome, error)
	Unfollow(ctx context.Context, session, gateway string) (following.Outcome, error)
	Adopt(ctx context.Context, asked following.Adoption) (following.Outcome, error)
}

// FollowNeeds is what the commands that make a gateway follow a session ask of their host.
type FollowNeeds struct {
	Messages  *clitext.Messages
	Language  func() i18n.Language
	Followers Followers
}

type followReply struct {
	Session   string            `json:"session"`
	Gateway   string            `json:"gateway"`
	Mode      following.Mode    `json:"mode,omitempty"`
	Level     string            `json:"level,omitempty"`
	Gateways  []string          `json:"gateways"`
	Levels    map[string]string `json:"levels"`
	AppliesAt string            `json:"appliesAt"`
	Warning   string            `json:"warning,omitempty"`
}

// Follows returns the commands that choose the gateways of a session, each under the name that name gives it.
func Follows(name func(verb string) command.Name, needs FollowNeeds) []command.Command {
	return []command.Command{
		command.Leaf(name(verbFollow), contracts.EffectWrite, needs.follow).
			Role(contracts.RoleOperator).Reach(contracts.UIReachAll()).Access(authz.SessionResource).SessionParam(paramName).AcrossPersons(true).
			Param(paramName, clitext.CmdParamSessionName, true).
			ValueParam(paramGateway, clitext.CmdParamSessionFollowGateway, true).
			ValueParam(paramFollowMode, clitext.CmdParamSessionFollowMode, false).
			ValueParam(paramFollowLevel, clitext.CmdParamSessionFollowLevel, false),
		command.Leaf(name(verbUnfollow), contracts.EffectWrite, needs.unfollow).
			Role(contracts.RoleOperator).Reach(contracts.UIReachAll()).Access(authz.SessionResource).SessionParam(paramName).AcrossPersons(true).
			Param(paramName, clitext.CmdParamSessionName, true).
			ValueParam(paramGateway, clitext.CmdParamSessionFollowGateway, true),
		command.Leaf(name(verbAdoptSalon), contracts.EffectWrite, needs.adopt).
			Role(contracts.RoleOperator).Access(authz.SessionResource).Reach(contracts.UIReachAll()).
			Param(paramName, clitext.CmdParamSessionName, true).
			ValueParam(paramGateway, clitext.CmdParamSessionFollowGateway, true).
			ValueParam(paramSalon, clitext.CmdParamSessionAdoptSalon, true).
			ValueParam(paramFollowLevel, clitext.CmdParamSessionFollowLevel, false),
	}
}

func (n FollowNeeds) follow(ctx context.Context, input command.Input) (contracts.Result, error) {
	mode, err := following.ParseMode(input.Get(paramFollowMode))
	if err != nil {
		return contracts.Result{}, err
	}
	level, err := following.ParseLevel(input.Get(paramFollowLevel))
	if err != nil {
		return contracts.Result{}, err
	}
	asked := following.Request{Session: slug.Of(input.Get(paramName)), Gateway: gatewayOf(input), Mode: mode, Level: level}
	outcome, err := n.Followers.Follow(ctx, asked)
	return n.reply(followReply{Session: asked.Session, Gateway: asked.Gateway, Mode: mode, Level: level}, outcome, err)
}

func (n FollowNeeds) unfollow(ctx context.Context, input command.Input) (contracts.Result, error) {
	session, gateway := slug.Of(input.Get(paramName)), gatewayOf(input)
	outcome, err := n.Followers.Unfollow(ctx, session, gateway)
	return n.reply(followReply{Session: session, Gateway: gateway}, outcome, err)
}

func (n FollowNeeds) adopt(ctx context.Context, input command.Input) (contracts.Result, error) {
	level, err := following.ParseLevel(input.Get(paramFollowLevel))
	if err != nil {
		return contracts.Result{}, err
	}
	asked := following.Adoption{Session: slug.Of(input.Get(paramName)), Gateway: gatewayOf(input), Level: level, Salon: strings.TrimSpace(input.Get(paramSalon))}
	outcome, err := n.Followers.Adopt(ctx, asked)
	return n.reply(followReply{Session: asked.Session, Gateway: asked.Gateway, Level: level}, outcome, err)
}

func gatewayOf(input command.Input) string {
	return strings.TrimSpace(input.Get(paramGateway))
}

func (n FollowNeeds) reply(said followReply, outcome following.Outcome, err error) (contracts.Result, error) {
	if err != nil {
		return contracts.Result{}, err
	}
	said.Gateways, said.Levels, said.AppliesAt = outcome.Gateways, outcome.Levels, appliesNextStart
	if outcome.Live {
		said.AppliesAt = appliesLive
	}
	if outcome.LeftOpen {
		said.Warning = n.Messages.Line(n.Language(), clitext.HostWarnSalonArchive, nil)
	}
	document, err := json.Marshal(said)
	return cli.Data(string(document), err)
}
