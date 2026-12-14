package clitext

// Keys of the session git verb: its usage and its refusals.
const (
	CmdHelpSessionGit      = "cli.help.cmd.session.git"
	CmdParamSessionGitName = "cli.help.param.session.git.name"

	SessionGitNoBase   = "cli.session.git.no_base"
	SessionGitNoDir    = "cli.session.git.no_dir"
	SessionGitRemote   = "cli.session.git.remote"
	SessionGitBadBase  = "cli.session.git.bad_base"
	SessionGitNotRepo  = "cli.session.git.not_repo"
	SessionGitDetached = "cli.session.git.detached"
	SessionGitRead     = "cli.session.git.read"
	SessionGitGone     = "cli.session.git.gone"
)

func sessionGitKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpSessionGit:      nil,
		CmdParamSessionGitName: nil,

		SessionGitNoBase:   {ParamName},
		SessionGitNoDir:    {ParamName},
		SessionGitRemote:   {ParamName},
		SessionGitBadBase:  {ParamName},
		SessionGitNotRepo:  {ParamName},
		SessionGitDetached: {ParamName},
		SessionGitRead:     {ParamName},
		SessionGitGone:     {ParamName},
	}
}
