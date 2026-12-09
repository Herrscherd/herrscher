package clitext

// ParamOption names the option a refusal of recursion names.
const ParamOption = "Option"

// Keys of the git refusals of the gitenv package, rendered wherever they reach an operator.
const (
	GitSubmoduleRefused   = "cli.worktree.git_submodule_refused"
	GitRecursionRefused   = "cli.worktree.git_recursion_refused"
	GitUploadPackRefused  = "cli.worktree.git_uploadpack_refused"
	GitConfigRefused      = "cli.worktree.git_config_refused"
	GitSettingsUnreadable = "cli.worktree.git_settings_unreadable"
)

func gitKeys() map[Key][]string {
	return map[Key][]string{
		GitSubmoduleRefused:   {},
		GitRecursionRefused:   {ParamOption},
		GitUploadPackRefused:  {ParamKey},
		GitConfigRefused:      {ParamKey},
		GitSettingsUnreadable: {ParamErr},
	}
}
