package clitext

// Help and error keys of the session commits verb.
const (
	CmdHelpSessionCommits = "cli.help.cmd.session.commits"

	SessionCommitsGit     = "cli.session.commits.git"
	SessionCommitsShape   = "cli.session.commits.shape"
	SessionCommitsBadBase = "cli.session.commits.bad_base"
	SessionCommitsRemote  = "cli.session.commits.remote"
	SessionCommitsNoDir   = "cli.session.commits.no_dir"
)

func sessionCommitsKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpSessionCommits: nil,

		SessionCommitsGit:     {ParamName},
		SessionCommitsShape:   {ParamName},
		SessionCommitsBadBase: {ParamName},
		SessionCommitsRemote:  {ParamName},
		SessionCommitsNoDir:   {ParamName},
	}
}
