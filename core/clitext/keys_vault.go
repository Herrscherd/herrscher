package clitext

const (
	CmdHelpVaultSet    = "cli.help.cmd.vault.set"
	CmdHelpVaultRemove = "cli.help.cmd.vault.rm"
	CmdHelpVaultRotate = "cli.help.cmd.vault.rotate"
	CmdHelpVaultList   = "cli.help.cmd.vault.list"
	CmdParamVaultName  = "cli.help.param.vault.name"
	CmdParamVaultValue = "cli.help.param.vault.value"
	CmdParamVaultType  = "cli.help.param.vault.type"
	HostVaultSet       = "cli.host.vault.set"
	HostVaultRemove    = "cli.host.vault.rm"
	HostVaultRotate    = "cli.host.vault.rotate"
	HostVaultListEmpty = "cli.host.vault.list_empty"
	HostVaultListRow   = "cli.host.vault.list_row"
	ParamVaultType     = "Type"
	ParamVaultUpdated  = "Updated"
)

func vaultKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpVaultSet:    nil,
		CmdHelpVaultRemove: nil,
		CmdHelpVaultRotate: nil,
		CmdHelpVaultList:   nil,
		CmdParamVaultName:  nil,
		CmdParamVaultValue: nil,
		CmdParamVaultType:  nil,
		HostVaultSet:       {ParamName},
		HostVaultRemove:    {ParamName},
		HostVaultRotate:    nil,
		HostVaultListEmpty: nil,
		HostVaultListRow:   {ParamName, ParamVaultType, ParamVaultUpdated},
	}
}
