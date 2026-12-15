package clitext

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/localized"
)

type gitRefusal struct {
	refusal error
	key     Key
	params  Params
	detail  error
}

func findGitRefusal(err error) (gitRefusal, bool) {
	var uploadPack gitenv.UploadPackRefusalError
	if errors.As(err, &uploadPack) {
		return gitRefusal{refusal: uploadPack, key: GitUploadPackRefused, params: Params{ParamKey: uploadPack.Key}}, true
	}
	var config gitenv.ConfigRefusalError
	if errors.As(err, &config) {
		return gitRefusal{refusal: config, key: GitConfigRefused, params: Params{ParamKey: config.Key}}, true
	}
	var recursion gitenv.RecursionRefusalError
	if errors.As(err, &recursion) {
		return gitRefusal{refusal: recursion, key: GitRecursionRefused, params: Params{ParamOption: recursion.Option}}, true
	}
	var commandConfig gitenv.CommandConfigRefusalError
	if errors.As(err, &commandConfig) {
		return gitRefusal{refusal: commandConfig, key: GitCommandConfigRefused, params: Params{ParamVerb: commandConfig.Verb, ParamKey: commandConfig.Key}}, true
	}
	var programOption gitenv.ProgramOptionRefusalError
	if errors.As(err, &programOption) {
		return gitRefusal{refusal: programOption, key: GitProgramOptionRefused, params: Params{ParamOption: programOption.Option}}, true
	}
	var origin gitenv.OriginRefusalError
	if errors.As(err, &origin) {
		return gitRefusal{refusal: origin, key: GitOriginRefused, params: Params{ParamOrigin: origin.Origin}}, true
	}
	var globalOption gitenv.UnknownGlobalOptionError
	if errors.As(err, &globalOption) {
		return gitRefusal{refusal: globalOption, key: GitGlobalOptionRefused, params: Params{ParamOption: globalOption.Option}}, true
	}
	var redirect gitenv.GlobalRedirectRefusalError
	if errors.As(err, &redirect) {
		return gitRefusal{refusal: redirect, key: GitRedirectRefused, params: Params{ParamOption: redirect.Option}}, true
	}
	var verb gitenv.UnknownVerbError
	if errors.As(err, &verb) {
		return gitRefusal{refusal: verb, key: GitVerbRefused, params: Params{ParamVerb: verb.Verb}}, true
	}
	var environment gitenv.EnvironmentConfigRefusalError
	if errors.As(err, &environment) {
		return gitRefusal{refusal: environment, key: GitEnvironmentRefused, params: Params{ParamKey: environment.Key}}, true
	}
	var worktree gitenv.WorktreeRedirectError
	if errors.As(err, &worktree) {
		return gitRefusal{refusal: worktree, key: GitWorktreeRefused}, true
	}
	var settings gitenv.SettingsError
	if errors.As(err, &settings) {
		return gitRefusal{refusal: settings, key: GitSettingsUnreadable, detail: settings.Err}, true
	}
	return gitRefusal{}, false
}

// IsGitRefusal reports whether err carries a typed refusal of the gitenv package.
func IsGitRefusal(err error) bool {
	_, found := findGitRefusal(err)
	return found
}

// GitRefusal returns the English and lang texts of the typed gitenv refusal in err, and false when it carries none or cannot be rendered.
func (m *Messages) GitRefusal(lang i18n.Language, err error) (string, string, bool) {
	found, ok := findGitRefusal(err)
	if !ok {
		return "", "", false
	}
	local, textErr := m.Text(lang, found.key, found.params)
	if textErr != nil {
		return "", "", false
	}
	if found.detail != nil {
		local += m.CauseDetail(lang, found.detail)
	}
	return found.refusal.Error(), local, true
}

// RefusalFailure reports whether err carries a typed gitenv refusal and returns its localized failure, wrapping err. A refusal whose text cannot be rendered returns that rendering error.
func (m *Messages) RefusalFailure(lang i18n.Language, err error) (bool, error) {
	found, ok := findGitRefusal(err)
	if !ok {
		return false, nil
	}
	if _, textErr := m.Text(lang, found.key, found.params); textErr != nil {
		return true, textErr
	}
	return true, localized.WrapDetailed(m, lang, err, found.key, found.params, func(lang i18n.Language) string {
		return m.CauseDetail(lang, found.detail)
	})
}
