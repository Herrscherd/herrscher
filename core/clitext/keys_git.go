package clitext

// ParamOption names the option a refusal of recursion names.
const ParamOption = "Option"

// Keys of the git refusals of the gitenv package and of the failures of git a checkout recognises, rendered wherever they reach an operator.
const (
	GitRecursionRefused     = "cli.worktree.git_recursion_refused"
	GitUploadPackRefused    = "cli.worktree.git_uploadpack_refused"
	GitConfigRefused        = "cli.worktree.git_config_refused"
	GitSettingsUnreadable   = "cli.worktree.git_settings_unreadable"
	GitCommandConfigRefused = "cli.worktree.git_command_config_refused"
	GitProgramOptionRefused = "cli.worktree.git_program_option_refused"
	GitOriginRefused        = "cli.worktree.git_origin_refused"
	GitGlobalOptionRefused  = "cli.worktree.git_global_option_refused"
	GitRedirectRefused      = "cli.worktree.git_redirect_refused"
	GitVerbRefused          = "cli.worktree.git_verb_refused"
	GitEnvironmentRefused   = "cli.worktree.git_environment_refused"
	GitWorktreeRefused      = "cli.worktree.git_worktree_refused"
	GitHostKeyUnconfirmed   = "cli.worktree.git_host_key_unconfirmed"
)

func gitKeys() map[Key][]string {
	return map[Key][]string{
		GitRecursionRefused:     {ParamOption},
		GitUploadPackRefused:    {ParamKey},
		GitConfigRefused:        {ParamKey},
		GitSettingsUnreadable:   nil,
		GitCommandConfigRefused: {ParamVerb, ParamKey},
		GitProgramOptionRefused: {ParamOption},
		GitOriginRefused:        {ParamOrigin},
		GitGlobalOptionRefused:  {ParamOption},
		GitRedirectRefused:      {ParamOption},
		GitVerbRefused:          {ParamVerb},
		GitEnvironmentRefused:   {ParamKey},
		GitWorktreeRefused:      nil,
		GitHostKeyUnconfirmed:   nil,
	}
}
