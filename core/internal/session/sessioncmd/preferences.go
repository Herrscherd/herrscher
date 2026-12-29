package sessioncmd

import (
	"context"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/language"
)

const (
	paramLang    = "lang"
	paramTitle   = "title"
	paramPercent = "percent"
)

// Preferences keeps the choices that a person makes for one session.
type Preferences interface {
	Speak(name, lang string) error
	Title(name, raw string) (string, error)
	CompactAt(name string, percent *int) error
}

// PreferenceNeeds is what the commands that set a preference ask of the daemon.
type PreferenceNeeds struct {
	Messages    *clitext.Messages
	Language    func() i18n.Language
	Preferences Preferences
}

// Lang returns the command that sets the language a session speaks.
func Lang(name func(verb string) command.Name, needs PreferenceNeeds) command.LeafNode {
	return command.Leaf(name("lang"), contracts.EffectWrite, func(_ context.Context, input command.Input) (contracts.Result, error) {
		return cli.Data(needs.speak(input.Get(paramName), input.Get(paramLang)))
	}).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramLang, clitext.CmdParamSessionLangLang, true)
}

func (needs PreferenceNeeds) speak(name, raw string) (string, error) {
	wanted := strings.TrimSpace(raw)
	if wanted == "" || wanted == language.Auto {
		return needs.speakLikeOperator(name)
	}
	choice, err := language.FromLocale(wanted)
	if err != nil {
		return "", needs.Messages.Failure(i18n.English, err, clitext.HostErrUnsupportedLang, clitext.Params{
			clitext.ParamLang:    raw,
			clitext.ParamChoices: clitext.Choices(language.Settings()),
		})
	}
	if err := needs.Preferences.Speak(name, choice.String()); err != nil {
		return "", err
	}
	return needs.Messages.For(choice).Text(clitext.HostSessionLangSet, clitext.Params{clitext.ParamName: name, clitext.ParamLang: choice.String()}), nil
}

func (needs PreferenceNeeds) speakLikeOperator(name string) (string, error) {
	if err := needs.Preferences.Speak(name, ""); err != nil {
		return "", err
	}
	operator := needs.Language()
	return needs.Messages.For(operator).Text(clitext.HostSessionLangReset, clitext.Params{clitext.ParamName: name, clitext.ParamLang: i18n.Resolve(operator).String()}), nil
}

// Title returns the command that sets the title a session is shown under.
func Title(name func(verb string) command.Name, needs PreferenceNeeds) command.LeafNode {
	return command.Leaf(name("set-title"), contracts.EffectWrite, func(_ context.Context, input command.Input) (contracts.Result, error) {
		return cli.Data(needs.title(input.Get(paramName), input.Get(paramTitle)))
	}).Role(contracts.RoleOperator).Sessions(command.SessionAll).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramTitle, clitext.CmdParamSessionSetTitleTitle, true)
}

func (needs PreferenceNeeds) title(name, raw string) (string, error) {
	kept, err := needs.Preferences.Title(name, raw)
	if err != nil {
		return "", err
	}
	translator := needs.Messages.For(needs.Language())
	if kept == "" {
		return translator.Text(clitext.HostSessionTitleReset, clitext.Params{clitext.ParamName: name}), nil
	}
	return translator.Text(clitext.HostSessionTitleSet, clitext.Params{clitext.ParamName: name, clitext.ParamTitle: kept}), nil
}

// SetCompact returns the command that sets how full its context is when a session summarises its conversation.
func SetCompact(name func(verb string) command.Name, needs PreferenceNeeds) command.LeafNode {
	return command.Leaf(name("set-compact"), contracts.EffectAdmin, func(_ context.Context, input command.Input) (contracts.Result, error) {
		return contracts.Result{}, needs.compactAt(input.Get(paramName), input.Get(paramPercent))
	}).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramPercent, clitext.CmdParamSessionSetCompactPercent, false)
}

func (needs PreferenceNeeds) compactAt(name, raw string) error {
	if raw == "" {
		return needs.Preferences.CompactAt(name, nil)
	}
	percent, err := strconv.Atoi(raw)
	if err != nil {
		return needs.Messages.CausedFailure(i18n.English, err, clitext.SessionPercent, clitext.Params{"Raw": raw})
	}
	if err := backend.ValidateAutoCompactPercent(percent); err != nil {
		return err
	}
	return needs.Preferences.CompactAt(name, &percent)
}
