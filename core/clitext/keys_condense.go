package clitext

const CmdParamCondenseFilter = "cli.help.param.condense.filter"

func condenseKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{"condense"}): nil,
		CmdParamCondenseFilter:               nil,
	}
}
