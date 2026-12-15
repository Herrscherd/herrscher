package clitext

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

type gitRefusal struct {
	refusal error
	key     Key
	params  Params
}

func findGitRefusal(err error) (gitRefusal, bool) {
	var uploadPack gitenv.UploadPackRefusalError
	if errors.As(err, &uploadPack) {
		return gitRefusal{uploadPack, GitUploadPackRefused, Params{ParamKey: uploadPack.Key}}, true
	}
	var config gitenv.ConfigRefusalError
	if errors.As(err, &config) {
		return gitRefusal{config, GitConfigRefused, Params{ParamKey: config.Key}}, true
	}
	var recursion gitenv.RecursionRefusalError
	if errors.As(err, &recursion) {
		return gitRefusal{recursion, GitRecursionRefused, Params{ParamOption: recursion.Option}}, true
	}
	var commandConfig gitenv.CommandConfigRefusalError
	if errors.As(err, &commandConfig) {
		return gitRefusal{commandConfig, GitCommandConfigRefused, Params{ParamVerb: commandConfig.Verb, ParamKey: commandConfig.Key}}, true
	}
	var programOption gitenv.ProgramOptionRefusalError
	if errors.As(err, &programOption) {
		return gitRefusal{programOption, GitProgramOptionRefused, Params{ParamOption: programOption.Option}}, true
	}
	var origin gitenv.OriginRefusalError
	if errors.As(err, &origin) {
		return gitRefusal{origin, GitOriginRefused, Params{ParamOrigin: origin.Origin}}, true
	}
	var globalOption gitenv.UnknownGlobalOptionError
	if errors.As(err, &globalOption) {
		return gitRefusal{globalOption, GitGlobalOptionRefused, Params{ParamOption: globalOption.Option}}, true
	}
	var redirect gitenv.GlobalRedirectRefusalError
	if errors.As(err, &redirect) {
		return gitRefusal{redirect, GitRedirectRefused, Params{ParamOption: redirect.Option}}, true
	}
	var verb gitenv.UnknownVerbError
	if errors.As(err, &verb) {
		return gitRefusal{verb, GitVerbRefused, Params{ParamVerb: verb.Verb}}, true
	}
	var environment gitenv.EnvironmentConfigRefusalError
	if errors.As(err, &environment) {
		return gitRefusal{environment, GitEnvironmentRefused, Params{ParamKey: environment.Key}}, true
	}
	var worktree gitenv.WorktreeRedirectError
	if errors.As(err, &worktree) {
		return gitRefusal{worktree, GitWorktreeRefused, nil}, true
	}
	var settings gitenv.SettingsError
	if errors.As(err, &settings) {
		return gitRefusal{settings, GitSettingsUnreadable, Params{ParamErr: settings.Err.Error()}}, true
	}
	return gitRefusal{}, false
}

// IsGitRefusal reports whether err carries a typed refusal of the gitenv package.
func IsGitRefusal(err error) bool {
	_, found := findGitRefusal(err)
	return found
}

// GitRefusal reports the typed refusal of the gitenv package found in err, with its
// English text and its text rendered in lang. found is false when err carries no
// refusal, or when the catalog cannot render it.
func (m *Messages) GitRefusal(lang i18n.Language, err error) (string, string, bool) {
	found, ok := findGitRefusal(err)
	if !ok {
		return "", "", false
	}
	local, textErr := m.Text(lang, found.key, found.params)
	if textErr != nil {
		return "", "", false
	}
	return found.refusal.Error(), local, true
}

// GitRefusalFailure returns err read as the text of its typed gitenv refusal in lang, and false when err carries none.
func (m *Messages) GitRefusalFailure(lang i18n.Language, err error) (error, bool) {
	found, ok := findGitRefusal(err)
	if !ok {
		return nil, false
	}
	return m.Failure(lang, err, found.key, found.params), true
}
