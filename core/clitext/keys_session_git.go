package clitext

// Keys of the session git verb: its usage, its outcomes and the faults of reading the git state.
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

	HostFaultSessionGitRemote   = "cli.host.fault.session_git_remote"
	HostFaultSessionGitNoDir    = "cli.host.fault.session_git_no_dir"
	HostFaultSessionGitDetached = "cli.host.fault.session_git_detached"
	HostFaultSessionGitRead     = "cli.host.fault.session_git_read"
	HostFaultGitLogShape        = "cli.host.fault.git_log_shape"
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

		HostFaultSessionGitRemote:   nil,
		HostFaultSessionGitNoDir:    nil,
		HostFaultSessionGitDetached: nil,
		HostFaultSessionGitRead:     nil,
		HostFaultGitLogShape:        nil,
	}
}
