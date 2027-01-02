package skillcmd

import (
	"context"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func (c commands) promote(ctx context.Context, input command.Input) (contracts.Result, error) {
	key := cli.FirstOperand("", input.Rest)
	if key == "" {
		return contracts.Result{}, c.failure(nil, clitext.HostFaultSkillKeyMissing, nil)
	}
	actor, err := c.writer(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	owner, err := c.ownerOf(actor, input.Get(paramOwner))
	if err != nil {
		return contracts.Result{}, err
	}
	return c.Lend(ctx, func(held memory.Memory) (contracts.Result, error) {
		learned, err := held.Recall(ctx, key, 0)
		if err != nil {
			return contracts.Result{}, c.unknownKey(actor, key, err)
		}
		promotion := skilllibrary.Promotion{Key: key, Node: learned.Root, Name: strings.TrimSpace(input.Get(paramAs)), Owner: owner, Note: input.Get(paramNote)}
		promoted, err := c.Desk.Promote(ctx, actor, promotion)
		if err != nil {
			return contracts.Result{}, c.promotionFault(promotion, err)
		}
		return c.written(actor, clitext.HostSkillLibPromoted, clitext.Params{clitext.ParamKey: key, clitext.ParamName: promoted.Skill.Name(), clitext.ParamVersion: promoted.Skill.Current().Number}, promoted), nil
	})
}

func (c commands) unknownKey(actor authz.Actor, key string, cause error) error {
	params := clitext.Params{clitext.ParamKey: key}
	if !actor.IsLocal() {
		slog.Default().Warn("the memory gave no entry for the key to promote", "key", key, "err", cause)
		return c.failure(nil, clitext.HostFaultSkillKeyUnknown, params)
	}
	return c.Messages.CausedFailure(i18n.English, cause, clitext.HostFaultSkillKeyUnknown, clitext.Printable(params))
}
