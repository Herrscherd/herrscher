package clitext

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

// GitRefusal reports the typed refusal of the gitenv package found in err, with its
// English text and its text rendered in lang. found is false when err carries no
// refusal, or when the catalog cannot render it.
func (m *Messages) GitRefusal(lang i18n.Language, err error) (string, string, bool) {
	var uploadPack gitenv.UploadPackRefusalError
	if errors.As(err, &uploadPack) {
		return m.localizeRefusal(lang, uploadPack, GitUploadPackRefused, Params{ParamKey: uploadPack.Key})
	}
	var config gitenv.ConfigRefusalError
	if errors.As(err, &config) {
		return m.localizeRefusal(lang, config, GitConfigRefused, Params{ParamKey: config.Key})
	}
	var recursion gitenv.RecursionRefusalError
	if errors.As(err, &recursion) {
		return m.localizeRefusal(lang, recursion, GitRecursionRefused, Params{ParamOption: recursion.Option})
	}
	var commandConfig gitenv.CommandConfigRefusalError
	if errors.As(err, &commandConfig) {
		return m.localizeRefusal(lang, commandConfig, GitCommandConfigRefused, Params{ParamVerb: commandConfig.Verb, ParamKey: commandConfig.Key})
	}
	var programOption gitenv.ProgramOptionRefusalError
	if errors.As(err, &programOption) {
		return m.localizeRefusal(lang, programOption, GitProgramOptionRefused, Params{ParamOption: programOption.Option})
	}
	var origin gitenv.OriginRefusalError
	if errors.As(err, &origin) {
		return m.localizeRefusal(lang, origin, GitOriginRefused, Params{ParamOrigin: origin.Origin})
	}
	var globalOption gitenv.UnknownGlobalOptionError
	if errors.As(err, &globalOption) {
		return m.localizeRefusal(lang, globalOption, GitGlobalOptionRefused, Params{ParamOption: globalOption.Option})
	}
	var redirect gitenv.GlobalRedirectRefusalError
	if errors.As(err, &redirect) {
		return m.localizeRefusal(lang, redirect, GitRedirectRefused, Params{ParamOption: redirect.Option})
	}
	var verb gitenv.UnknownVerbError
	if errors.As(err, &verb) {
		return m.localizeRefusal(lang, verb, GitVerbRefused, Params{ParamVerb: verb.Verb})
	}
	var environment gitenv.EnvironmentConfigRefusalError
	if errors.As(err, &environment) {
		return m.localizeRefusal(lang, environment, GitEnvironmentRefused, Params{ParamKey: environment.Key})
	}
	var worktree gitenv.WorktreeRedirectError
	if errors.As(err, &worktree) {
		return m.localizeRefusal(lang, worktree, GitWorktreeRefused, nil)
	}
	var settings gitenv.SettingsError
	if errors.As(err, &settings) {
		return m.localizeRefusal(lang, settings, GitSettingsUnreadable, Params{ParamErr: settings.Err.Error()})
	}
	return "", "", false
}

func (m *Messages) localizeRefusal(lang i18n.Language, refusal error, key Key, params Params) (string, string, bool) {
	local, err := m.Text(lang, key, params)
	if err != nil {
		return "", "", false
	}
	return refusal.Error(), local, true
}
