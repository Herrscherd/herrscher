package clitext

// Help and error keys of the session changes verb.
const (
	CmdHelpSessionChanges         = "cli.help.cmd.session.changes"
	CmdParamSessionChangesSummary = "cli.help.param.session.changes.summary"

	SessionChangesNoBase  = "cli.session.changes.no_base"
	SessionChangesNoDir   = "cli.session.changes.no_dir"
	SessionChangesGit     = "cli.session.changes.git"
	SessionChangesShape   = "cli.session.changes.shape"
	SessionChangesRemote  = "cli.session.changes.remote"
	SessionChangesBadBase = "cli.session.changes.bad_base"
)

func sessionChangesKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpSessionChanges:         nil,
		CmdParamSessionChangesSummary: nil,

		SessionChangesNoBase:  {ParamName},
		SessionChangesNoDir:   {ParamName},
		SessionChangesGit:     {ParamName},
		SessionChangesShape:   {ParamName},
		SessionChangesRemote:  {ParamName},
		SessionChangesBadBase: {ParamName},
	}
}
