package clitext

// Session changes keys: the help, parameter and error texts of session changes.
const (
	CmdHelpSessionChanges      = "cli.help.cmd.session.changes"
	CmdParamSessionChangesName = "cli.help.param.session.changes.name"

	SessionChangesNoBase = "cli.session.changes.no_base"
	SessionChangesRemote = "cli.session.changes.remote"
)

func sessionChangesKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpSessionChanges:      nil,
		CmdParamSessionChangesName: nil,

		SessionChangesNoBase: {ParamName},
		SessionChangesRemote: {ParamName},
	}
}
