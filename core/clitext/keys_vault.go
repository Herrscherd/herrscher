package clitext

// Keys of the vault verbs and of where their key lives, as the catalogues write them.
const (
	CmdHelpVaultSet             = "cli.help.cmd.vault.set"
	CmdHelpVaultRemove          = "cli.help.cmd.vault.rm"
	CmdHelpVaultRotate          = "cli.help.cmd.vault.rotate"
	CmdHelpVaultList            = "cli.help.cmd.vault.list"
	CmdHelpVaultExport          = "cli.help.cmd.vault.export"
	CmdParamVaultTo             = "cli.help.param.vault.to"
	CmdParamVaultOut            = "cli.help.param.vault.out"
	CmdParamVaultName           = "cli.help.param.vault.name"
	CmdParamVaultType           = "cli.help.param.vault.type"
	HostVaultSet                = "cli.host.vault.set"
	HostVaultRemove             = "cli.host.vault.rm"
	HostVaultRotate             = "cli.host.vault.rotate"
	HostVaultExport             = "cli.host.vault.export"
	HostVaultListEmpty          = "cli.host.vault.list_empty"
	HostVaultListRow            = "cli.host.vault.list_row"
	HostVaultKeyKeyring         = "cli.host.vault.key_keyring"
	HostVaultKeyFile            = "cli.host.vault.key_file"
	HostVaultKeyExpectKeyring   = "cli.host.vault.key_expect_keyring"
	HostVaultKeyExpectFile      = "cli.host.vault.key_expect_file"
	HostVaultKeyAbsent          = "cli.host.vault.key_absent"
	HostVaultKeyringTimeout     = "cli.host.vault.keyring_timeout"
	HostVaultKeyringUnavailable = "cli.host.vault.keyring_unavailable"
	HostVaultKeyringUnreadable  = "cli.host.vault.keyring_unreadable"
	HostVaultValuePrompt        = "cli.host.vault.value_prompt"
	HostVaultValueTooLarge      = "cli.host.vault.value_too_large"
	HostVaultValueRead          = "cli.host.vault.value_read"
	ParamVaultType              = "Type"
	ParamVaultUpdated           = "Updated"
	ParamVaultAccount           = "Account"
	ParamVaultPath              = "Path"
	ParamVaultPlace             = "Place"
)

func vaultKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpVaultSet:             nil,
		CmdHelpVaultRemove:          nil,
		CmdHelpVaultRotate:          nil,
		CmdHelpVaultList:            nil,
		CmdHelpVaultExport:          nil,
		CmdParamVaultTo:             nil,
		CmdParamVaultOut:            nil,
		HostVaultExport:             {ParamVaultPath},
		CmdParamVaultName:           nil,
		CmdParamVaultType:           nil,
		HostVaultSet:                {ParamName},
		HostVaultRemove:             {ParamName},
		HostVaultRotate:             nil,
		HostVaultListEmpty:          nil,
		HostVaultListRow:            {ParamName, ParamVaultType, ParamVaultUpdated},
		HostVaultKeyKeyring:         {ParamVaultAccount},
		HostVaultKeyFile:            {ParamVaultPath},
		HostVaultKeyExpectKeyring:   {ParamVaultAccount},
		HostVaultKeyExpectFile:      {ParamVaultPath},
		HostVaultKeyAbsent:          {ParamVaultPlace},
		HostVaultKeyringTimeout:     nil,
		HostVaultKeyringUnavailable: nil,
		HostVaultKeyringUnreadable:  nil,
		HostVaultValuePrompt:        nil,
		HostVaultValueTooLarge:      nil,
		HostVaultValueRead:          nil,
	}
}
