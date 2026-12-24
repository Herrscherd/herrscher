package clitext

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/localized"
)

type gitRefusal struct {
	key    Key
	params Params
	detail error
}

func gitRefusalAt(err error) (gitRefusal, bool) {
	switch typed := any(err).(type) {
	case gitenv.UploadPackRefusalError:
		return gitRefusal{key: GitUploadPackRefused, params: Params{ParamKey: typed.Key}}, true
	case gitenv.ConfigRefusalError:
		return gitRefusal{key: GitConfigRefused, params: Params{ParamKey: typed.Key}}, true
	case gitenv.RecursionRefusalError:
		return gitRefusal{key: GitRecursionRefused, params: Params{ParamOption: typed.Option}}, true
	case gitenv.CommandConfigRefusalError:
		return gitRefusal{key: GitCommandConfigRefused, params: Params{ParamVerb: typed.Verb, ParamKey: typed.Key}}, true
	case gitenv.ProgramOptionRefusalError:
		return gitRefusal{key: GitProgramOptionRefused, params: Params{ParamOption: typed.Option}}, true
	case gitenv.OriginRefusalError:
		return gitRefusal{key: GitOriginRefused, params: Params{ParamOrigin: typed.Origin}}, true
	case gitenv.UnknownGlobalOptionError:
		return gitRefusal{key: GitGlobalOptionRefused, params: Params{ParamOption: typed.Option}}, true
	case gitenv.GlobalRedirectRefusalError:
		return gitRefusal{key: GitRedirectRefused, params: Params{ParamOption: typed.Option}}, true
	case gitenv.UnknownVerbError:
		return gitRefusal{key: GitVerbRefused, params: Params{ParamVerb: typed.Verb}}, true
	case gitenv.EnvironmentConfigRefusalError:
		return gitRefusal{key: GitEnvironmentRefused, params: Params{ParamKey: typed.Key}}, true
	case gitenv.WorktreeRedirectError:
		return gitRefusal{key: GitWorktreeRefused}, true
	case gitenv.SettingsError:
		return gitRefusal{key: GitSettingsUnreadable, detail: typed.Err}, true
	}
	return gitRefusal{}, false
}

func findGitRefusal(err error) (gitRefusal, bool) {
	if err == nil {
		return gitRefusal{}, false
	}
	if refusal, found := gitRefusalAt(err); found {
		return refusal, true
	}
	for _, branch := range branchesOf(err) {
		if refusal, found := findGitRefusal(branch); found {
			return refusal, true
		}
	}
	return gitRefusal{}, false
}

// IsGitRefusal reports whether err carries a typed refusal of the gitenv package.
func IsGitRefusal(err error) bool {
	_, found := findGitRefusal(err)
	return found
}

func (m *Messages) gitRefusalText(lang i18n.Language, err error) (string, bool) {
	refusal, found := gitRefusalAt(err)
	if !found {
		return "", false
	}
	text, textErr := m.Text(lang, refusal.key, refusal.params)
	if textErr != nil {
		return "", false
	}
	return text + m.CauseDetail(lang, refusal.detail), true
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
