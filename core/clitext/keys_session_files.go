package clitext

const (
	CmdParamSessionFilesQuery = "cli.help.param.session.files.query"
	CmdParamSessionFilesLimit = "cli.help.param.session.files.limit"
)

func sessionFilesKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamSessionFilesQuery: nil,
		CmdParamSessionFilesLimit: nil,
	}
}
