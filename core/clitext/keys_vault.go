package clitext

const (
	CmdHelpVaultSet        = "cli.help.cmd.vault.set"
	CmdHelpVaultRemove     = "cli.help.cmd.vault.rm"
	CmdHelpVaultRotate     = "cli.help.cmd.vault.rotate"
	CmdHelpVaultList       = "cli.help.cmd.vault.list"
	CmdParamVaultName      = "cli.help.param.vault.name"
	CmdParamVaultType      = "cli.help.param.vault.type"
	HostVaultSet           = "cli.host.vault.set"
	HostVaultRemove        = "cli.host.vault.rm"
	HostVaultRotate        = "cli.host.vault.rotate"
	HostVaultListEmpty     = "cli.host.vault.list_empty"
	HostVaultListRow       = "cli.host.vault.list_row"
	HostVaultKeyKeyring    = "cli.host.vault.key_keyring"
	HostVaultKeyFile       = "cli.host.vault.key_file"
	HostVaultKeyAbsent     = "cli.host.vault.key_absent"
	HostVaultValuePrompt   = "cli.host.vault.value_prompt"
	HostVaultValueTooLarge = "cli.host.vault.value_too_large"
	HostVaultValueRead     = "cli.host.vault.value_read"
	ParamVaultType         = "Type"
	ParamVaultUpdated      = "Updated"
	ParamVaultAccount      = "Account"
	ParamVaultPath         = "Path"
)

func vaultKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpVaultSet:        nil,
		CmdHelpVaultRemove:     nil,
		CmdHelpVaultRotate:     nil,
		CmdHelpVaultList:       nil,
		CmdParamVaultName:      nil,
		CmdParamVaultType:      nil,
		HostVaultSet:           {ParamName},
		HostVaultRemove:        {ParamName},
		HostVaultRotate:        nil,
		HostVaultListEmpty:     nil,
		HostVaultListRow:       {ParamName, ParamVaultType, ParamVaultUpdated},
		HostVaultKeyKeyring:    {ParamVaultAccount},
		HostVaultKeyFile:       {ParamVaultPath},
		HostVaultKeyAbsent:     nil,
		HostVaultValuePrompt:   nil,
		HostVaultValueTooLarge: nil,
		HostVaultValueRead:     nil,
	}
}
