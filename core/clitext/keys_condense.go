package clitext

// CmdParamCondenseFilter is the help key of the --filter flag of condense.
const CmdParamCondenseFilter = "cli.help.param.condense.filter"

func condenseKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{"condense"}): nil,
		CmdParamCondenseFilter:               nil,
	}
}
