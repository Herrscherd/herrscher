package clitext

// ParamOption names the option a refusal of recursion names.
const ParamOption = "Option"

// Keys of the git refusals of the gitenv package, rendered wherever they reach an operator.
const (
	GitSubmoduleRefused     = "cli.worktree.git_submodule_refused"
	GitRecursionRefused     = "cli.worktree.git_recursion_refused"
	GitUploadPackRefused    = "cli.worktree.git_uploadpack_refused"
	GitConfigRefused        = "cli.worktree.git_config_refused"
	GitSettingsUnreadable   = "cli.worktree.git_settings_unreadable"
	GitCommandConfigRefused = "cli.worktree.git_command_config_refused"
	GitProgramOptionRefused = "cli.worktree.git_program_option_refused"
	GitOriginRefused        = "cli.worktree.git_origin_refused"
	GitGlobalOptionRefused  = "cli.worktree.git_global_option_refused"
	GitVerbRefused          = "cli.worktree.git_verb_refused"
	GitEnvironmentRefused   = "cli.worktree.git_environment_refused"
)

func gitKeys() map[Key][]string {
	return map[Key][]string{
		GitSubmoduleRefused:     {},
		GitRecursionRefused:     {ParamOption},
		GitUploadPackRefused:    {ParamKey},
		GitConfigRefused:        {ParamKey},
		GitSettingsUnreadable:   {ParamErr},
		GitCommandConfigRefused: {ParamVerb, ParamKey},
		GitProgramOptionRefused: {ParamOption},
		GitOriginRefused:        {ParamOrigin},
		GitGlobalOptionRefused:  {ParamOption},
		GitVerbRefused:          {ParamVerb},
		GitEnvironmentRefused:   {ParamKey},
	}
}
