package settingscmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/language"
)

const (
	familySet    = "set"
	paramChannel = "channel"
	paramPath    = "path"
	paramLang    = "lang"
)

func (c commands) setFamily(name func(string) command.Name) command.FamilyNode {
	return command.Family(
		name(familySet), contracts.RoleOperator,
		command.Leaf(name("home"), contracts.EffectAdmin, c.setHome).
			Param(paramChannel, clitext.CmdParamSetHomeChannel, true),
		command.Leaf(name("source"), contracts.EffectAdmin, c.setSource).
			Param(paramPath, clitext.CmdParamSetSourcePath, true),
		command.Leaf(name("lang"), contracts.EffectAdmin, c.setLang).
			Param(paramLang, clitext.CmdParamSetLangLang, false),
	).Access(familySet)
}

func (c commands) setHome(ctx context.Context, input command.Input) (contracts.Result, error) {
	home, err := c.Daemon.SetHome(ctx, input.Get(paramChannel))
	if err != nil {
		return contracts.Result{}, c.explainChoice(err)
	}
	return cli.Data(c.Messages.Text(c.Language(), clitext.HostHomeSet, clitext.Params{clitext.ParamChannel: home.Channel, clitext.ParamKind: home.Kind}))
}

func (c commands) setSource(_ context.Context, input command.Input) (contracts.Result, error) {
	path := input.Get(paramPath)
	if err := c.Daemon.SetSource(path); err != nil {
		return contracts.Result{}, c.explainChoice(err)
	}
	return cli.Data(c.Messages.Text(c.Language(), clitext.HostSourceSet, clitext.Params{clitext.ParamPath: path}))
}

func (c commands) setLang(_ context.Context, input command.Input) (contracts.Result, error) {
	spoken, err := c.Daemon.SetLanguage(input.Get(paramLang))
	if err != nil {
		return contracts.Result{}, c.explainChoice(err)
	}
	done := clitext.Key(clitext.HostLangReset)
	if spoken.Chosen {
		done = clitext.HostLangSet
	}
	return cli.Data(c.Messages.Text(spoken.Language, done, clitext.Params{clitext.ParamLang: spoken.Language.String()}))
}

func (c commands) explainChoice(err error) error {
	if unsupported, ok := errors.AsType[*settings.UnsupportedLanguageError](err); ok {
		return c.Messages.CausedFailure(i18n.English, unsupported.Cause, clitext.HostErrUnsupportedLang, clitext.Params{clitext.ParamLang: unsupported.Asked, clitext.ParamChoices: clitext.Choices(language.Settings())})
	}
	if unread, ok := errors.AsType[*settings.InspectError](err); ok {
		return c.Messages.CausedFailure(i18n.English, unread.Cause, clitext.HostErrInspectChannel, nil)
	}
	if unsaved, ok := errors.AsType[*settings.RecordError](err); ok {
		return c.Messages.CausedFailure(i18n.English, unsaved.Cause, clitext.HostErrPersist, nil)
	}
	return err
}
