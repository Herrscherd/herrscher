package clitext

// Keys of the drive verbs, of `herrscher drive add` and of the drives line of health.
const (
	CmdHelpDriveList          = "cli.help.cmd.drive.list"
	CmdHelpDriveLs            = "cli.help.cmd.drive.ls"
	CmdHelpDriveRead          = "cli.help.cmd.drive.read"
	CmdHelpDriveWrite         = "cli.help.cmd.drive.write"
	CmdHelpDriveLog           = "cli.help.cmd.drive.log"
	CmdHelpDriveGrant         = "cli.help.cmd.drive.grant"
	CmdHelpDriveRemove        = "cli.help.cmd.drive.remove"
	CmdHelpDriveUsage         = "cli.help.cmd.drive.usage"
	CmdHelpDrivePrune         = "cli.help.cmd.drive.prune"
	CmdParamDrivePruneSession = "cli.help.param.drive.prune_session"
	CmdParamDrivePruneGone    = "cli.help.param.drive.prune_gone"
	HostDriveUsageTree        = "cli.host.drive.usage_tree"
	HostDriveUsageTotal       = "cli.host.drive.usage_total"
	HostDrivePruned           = "cli.host.drive.pruned"
	CmdParamDriveName         = "cli.help.param.drive.drive"
	CmdParamDrivePath         = "cli.help.param.drive.path"
	CmdParamDriveTo           = "cli.help.param.drive.to"
	CmdParamDriveFrom         = "cli.help.param.drive.from"
	CmdParamDriveAgent        = "cli.help.param.drive.agent"
	CmdParamDriveAccess       = "cli.help.param.drive.access"
	CmdParamDriveSession      = "cli.help.param.drive.session"
	CmdParamDriveLimit        = "cli.help.param.drive.limit"
	HostDriveNone             = "cli.host.drive.none"
	HostDriveEmptyFolder      = "cli.host.drive.empty_folder"
	HostDriveTruncated        = "cli.host.drive.truncated"
	HostDriveCopied           = "cli.host.drive.copied"
	HostDriveWrote            = "cli.host.drive.wrote"
	HostDriveGranted          = "cli.host.drive.granted"
	HostDriveRemoved          = "cli.host.drive.removed"
	HostDriveLogEmpty         = "cli.host.drive.log_empty"
	HostDriveLogUnreadable    = "cli.host.drive.log_unreadable"
	HostDriveLogSuppressed    = "cli.host.drive.log_suppressed"
	DriveUsage                = "cli.drive.usage"
	DriveAdded                = "cli.drive.added"
	DriveSecretPrompt         = "cli.drive.secret_prompt"
	DriveSecretMissing        = "cli.drive.secret_missing"
	DriveSignInStarting       = "cli.drive.sign_in_starting"
	DriveAccountRequired      = "cli.drive.account_required"
	DriveAccessKeyMissing     = "cli.drive.access_key_missing"
	DriveUsernameMissing      = "cli.drive.username_missing"
	DriveProtonPrompt         = "cli.drive.password_prompt"
	DriveCodePrompt           = "cli.drive.code_prompt"
	HealthDrivesFacts         = "cli.health.facts.drives"
	CmdHelpDriveAdd           = "cli.help.cmd.drive.add"
	CmdParamDriveNew          = "cli.help.param.drive.new"
	CmdParamDriveKind         = "cli.help.param.drive.kind"
	CmdParamDriveFolders      = "cli.help.param.drive.folders"
	CmdParamDriveAgents       = "cli.help.param.drive.agents"
	CmdParamDriveSetting      = "cli.help.param.drive.setting"
	HostDriveAddRequested     = "cli.host.drive.add_requested"
	HostDriveSignedIn         = "cli.host.drive.signed_in"
	HealthDrivesNoRclone      = "cli.health.facts.drives_no_rclone"
)

// ParamDrive is the parameter that carries a drive name.
const ParamDrive = "Drive"

func driveKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpDriveList:                       nil,
		CmdHelpDriveLs:                         nil,
		CmdHelpDriveRead:                       nil,
		CmdHelpDriveWrite:                      nil,
		CmdHelpDriveLog:                        nil,
		CmdHelpDriveGrant:                      nil,
		CmdHelpDriveRemove:                     nil,
		CmdHelpDriveUsage:                      nil,
		CmdHelpDrivePrune:                      nil,
		CmdParamDrivePruneSession:              nil,
		CmdParamDrivePruneGone:                 nil,
		HostDriveUsageTree:                     {ParamName, ParamBytes},
		HostDriveUsageTotal:                    {ParamBytes, ParamLimit},
		HostDrivePruned:                        {ParamCount, ParamBytes},
		"cli.host.fault.drive_prune_target":    nil,
		CmdParamDriveName:                      nil,
		CmdParamDrivePath:                      nil,
		CmdParamDriveTo:                        nil,
		CmdParamDriveFrom:                      nil,
		CmdParamDriveAgent:                     nil,
		CmdParamDriveAccess:                    nil,
		CmdParamDriveSession:                   nil,
		CmdParamDriveLimit:                     nil,
		HostDriveNone:                          nil,
		HostDriveEmptyFolder:                   {ParamDrive, ParamPath},
		HostDriveTruncated:                     {ParamLimit},
		HostDriveCopied:                        {ParamBytes, ParamDrive, ParamPath, ParamTo},
		HostDriveWrote:                         {ParamBytes, ParamDrive, ParamPath},
		HostDriveGranted:                       {ParamDrive, ParamAgent, ParamAccess},
		HostDriveRemoved:                       {ParamDrive},
		HostDriveLogEmpty:                      nil,
		HostDriveLogUnreadable:                 {ParamCount},
		HostDriveLogSuppressed:                 {ParamCount},
		DriveUsage:                             {ParamKind},
		DriveAdded:                             {ParamDrive, ParamKind, ParamAccess},
		DriveSecretPrompt:                      nil,
		DriveSecretMissing:                     {ParamName},
		DriveSignInStarting:                    {ParamKind},
		DriveAccountRequired:                   nil,
		DriveAccessKeyMissing:                  nil,
		DriveUsernameMissing:                   nil,
		DriveProtonPrompt:                      nil,
		DriveCodePrompt:                        nil,
		HealthDrivesFacts:                      {ParamVersion, ParamCount},
		"cli.host.fault.drive_name_missing":    nil,
		"cli.host.fault.drive_mixed_forms":     nil,
		"cli.host.fault.drive_agent_missing":   nil,
		"cli.host.fault.drive_local_forbidden": nil,
		HealthDrivesNoRclone:                   {ParamCommand, ParamCount},
		CmdHelpDriveAdd:                        nil,
		CmdParamDriveNew:                       nil,
		CmdParamDriveKind:                      nil,
		CmdParamDriveFolders:                   nil,
		CmdParamDriveAgents:                    nil,
		CmdParamDriveSetting:                   nil,
		HostDriveAddRequested:                  {ParamDrive, ParamKind},
		HostDriveSignedIn:                      {ParamDrive, ParamKind, ParamAccess},
		"cli.host.fault.drive_add_outside":     nil,
		"cli.host.fault.drive_add_parameter":   nil,
		"cli.host.fault.drive_add_kind":        nil,
		"cli.host.fault.drive_add_value":       nil,
		"cli.host.fault.drive_add_folder":      nil,
		"cli.host.fault.drive_sign_in_busy":    nil,
		"cli.host.fault.drive_sign_in_late":    nil,
		"cli.host.fault.drive_sign_in_nowhere": nil,
	}
}
