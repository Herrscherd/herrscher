package clitext

// Keys of the session revert verb: its usage, its refusals and the paths and fingerprints it refuses.
const (
	CmdHelpSessionRevert      = "cli.help.cmd.session.revert"
	CmdParamSessionRevertPath = "cli.help.param.session.revert.path"
	CmdParamSessionRevertHash = "cli.help.param.session.revert.hash"

	SessionRevertBadPath         = "cli.session.revert.bad_path"
	SessionRevertGitDir          = "cli.session.revert.git_dir"
	SessionRevertBadHash         = "cli.session.revert.bad_hash"
	SessionRevertAbsent          = "cli.session.revert.absent"
	SessionRevertSymlink         = "cli.session.revert.symlink"
	SessionRevertUntracked       = "cli.session.revert.untracked"
	SessionRevertStale           = "cli.session.revert.stale"
	SessionRevertFailed          = "cli.session.revert.failed"
	SessionRevertSubmodule       = "cli.session.revert.submodule"
	SessionRevertUnstaged        = "cli.session.revert.unstaged"
	SessionRevertUnsupportedMode = "cli.session.revert.unsupported_mode"
	SessionRevertMalformedTree   = "cli.session.revert.malformed_tree"
	SessionRevertKept            = "cli.session.revert.kept"
	SessionRevertRestoreFailed   = "cli.session.revert.restore_failed"
	SessionRevertLateWrite       = "cli.session.revert.late_write"
)

func sessionRevertKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpSessionRevert:      nil,
		CmdParamSessionRevertPath: nil,
		CmdParamSessionRevertHash: nil,

		SessionRevertBadPath:   {ParamName, ParamPath},
		SessionRevertGitDir:    {ParamName, ParamPath},
		SessionRevertBadHash:   {ParamName, ParamPath},
		SessionRevertAbsent:    {ParamName, ParamPath},
		SessionRevertSymlink:   {ParamName, ParamPath},
		SessionRevertUntracked: {ParamName, ParamPath},
		SessionRevertStale:     {ParamName, ParamPath},
		SessionRevertFailed:    {ParamName, ParamPath},
		SessionRevertSubmodule: {ParamName, ParamPath},
		SessionRevertUnstaged:  {ParamName, ParamPath},

		SessionRevertUnsupportedMode: {ParamName, ParamPath},
		SessionRevertMalformedTree:   {ParamName, ParamPath},
		SessionRevertKept:            {ParamName, ParamPath, ParamTemp},
		SessionRevertRestoreFailed:   {ParamName, ParamPath, ParamTemp},
		SessionRevertLateWrite:       {ParamName, ParamPath, ParamTemp},
	}
}
