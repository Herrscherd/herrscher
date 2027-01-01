package agentcmd

import (
	"context"
	"errors"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func (c commands) explained(run runner) runner {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		result, err := run(ctx, input)
		if err != nil {
			return contracts.Result{}, c.explain(err)
		}
		return result, nil
	}
}

func (c commands) explain(err error) error {
	if refused, found := errors.AsType[*agent.ProfileValueError](err); found {
		return c.failure(err, clitext.HostErrAgentValue, clitext.Params{clitext.ParamField: refused.Field, clitext.ParamValue: refused.Value})
	}
	if held, found := errors.AsType[*agent.HasBotError](err); found {
		return c.failure(err, clitext.HostErrAgentHasBot, clitext.Params{clitext.ParamName: held.Name})
	}
	if keyErr, found := errors.AsType[*agent.BotKeyError](err); found {
		return c.failure(err, botKeyMessage(keyErr), clitext.Params{clitext.ParamKey: keyErr.Key})
	}
	if shared, found := errors.AsType[*agent.SharedSoulNameError](err); found {
		return c.failure(err, clitext.HostErrSharedSoulName, clitext.Params{clitext.ParamName: shared.Name})
	}
	if errors.Is(err, agent.ErrSoulPromptEmpty) {
		return c.failure(err, clitext.HostErrSoulPromptEmpty, nil)
	}
	if long, found := errors.AsType[*agent.SoulPromptTooLongError](err); found {
		return c.failure(err, clitext.HostErrSoulPromptTooLong, clitext.Params{clitext.ParamCount: long.Runes, clitext.ParamLimit: long.Limit})
	}
	if errors.Is(err, agent.ErrSoulDraftEmpty) {
		return c.failure(err, clitext.HostErrSoulDraftEmpty, nil)
	}
	if long, found := errors.AsType[*agent.SoulTooLongError](err); found {
		return c.failure(err, clitext.HostErrSoulTooLong, clitext.Params{clitext.ParamCount: long.Runes, clitext.ParamLimit: long.Limit})
	}
	if capped, found := errors.AsType[*agent.SoulDayCapError](err); found {
		return c.failure(err, clitext.HostErrSoulDayCap, clitext.Params{clitext.ParamCap: capped.Cap, clitext.ParamSpent: capped.Spent})
	}
	if unknown, found := errors.AsType[*agent.UnknownHostError](err); found {
		return c.failure(err, clitext.HostErrNoHostRegistered, clitext.Params{clitext.ParamHost: unknown.Host})
	}
	if unreadable, found := errors.AsType[*agent.UnreadableError](err); found {
		return c.unreadable(unreadable)
	}
	if refused, found := errors.AsType[*agent.AvatarRefusedError](err); found {
		return c.avatarRefused(refused)
	}
	return err
}

func (c commands) avatarRefused(err *agent.AvatarRefusedError) error {
	switch err.Reason {
	case agent.AvatarRefusedFormat:
		return c.failure(err, clitext.HostErrAvatarFormat, nil)
	case agent.AvatarRefusedBytes:
		return c.failure(err, clitext.HostErrAvatarBytes, clitext.Params{clitext.ParamMax: strconv.Itoa(agent.MaxAvatarBytes)})
	case agent.AvatarRefusedSide:
		return c.failure(err, clitext.HostErrAvatarSide, clitext.Params{clitext.ParamMax: strconv.Itoa(agent.MaxAvatarSide)})
	case agent.AvatarRefusedValue:
		return c.failure(err, clitext.HostErrAvatarValue, nil)
	case agent.AvatarRefusedMissing:
		return c.failure(err, clitext.HostErrAvatarMissing, nil)
	}
	return err
}

func (c commands) unreadable(err *agent.UnreadableError) error {
	switch err.Part {
	case agent.PartSoul:
		return c.causedBy(err.Err, clitext.HostErrReadSoul)
	case agent.PartVoice:
		return c.causedBy(err.Err, clitext.HostErrReadVoice)
	case agent.PartSkillsBudget:
		return c.failure(err, clitext.HostErrAgentSkillsBudgetRead, clitext.Params{clitext.ParamName: err.Name})
	}
	return err
}

func (c commands) unknownRule() error {
	return c.failure(gateway.ErrUnknownReplyRule, clitext.HostErrUnknownReplyRule, clitext.Params{clitext.ParamChoices: clitext.Choices(agent.ReplyRuleNames())})
}

func (c commands) badChannel(text string) error {
	return c.failure(agent.ErrBadChannel, clitext.HostErrBadChannel, clitext.Params{clitext.ParamChannel: text})
}

func (c commands) replyNotWritten(err error) error {
	if _, noticed := errors.AsType[contracts.NoticeError](err); noticed {
		return err
	}
	return c.causedBy(err, clitext.HostErrSetVoice)
}

func (c commands) failure(cause error, key clitext.Key, params clitext.Params) error {
	return c.Messages.Failure(c.Language(), cause, key, params)
}

func (c commands) causedBy(cause error, key clitext.Key) error {
	return c.Messages.CausedFailure(c.Language(), cause, key, clitext.Params{})
}

func botKeyMessage(keyErr *agent.BotKeyError) clitext.Key {
	switch {
	case errors.Is(keyErr.Cause, agent.ErrBotKeyShared):
		return clitext.HostErrBotKeyShared
	case errors.Is(keyErr.Cause, agent.ErrBotKeyTaken):
		return clitext.HostErrBotKeyTaken
	default:
		return clitext.HostErrBotKeyUnsynced
	}
}
