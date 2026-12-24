package clitext

// CmdParamCondenseFilter is the help key of the --filter flag of condense.
const CmdParamCondenseFilter = "cli.help.param.condense.filter"

// Keys of the condense messages.
const (
	CondenseFailed    = "cli.condense.failed"
	CondenseMarker    = "cli.condense.marker"
	CondenseNoSession = "cli.condense.no_session"
	CondenseSkipped   = "cli.condense.skipped"
	CondenseUsage     = "cli.condense.usage"
)

func condenseKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{"condense"}): nil,
		CmdParamCondenseFilter:               nil,
		CondenseFailed:                       nil,
		CondenseMarker:                       {ParamVaultPath},
		CondenseNoSession:                    {ParamVariable},
		CondenseSkipped:                      {ParamLimit},
		CondenseUsage:                        nil,
	}
}
