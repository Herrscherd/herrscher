package clitext

// Keys of the failures of a remote session.
const (
	RemoteExtractArchive = "cli.remote.extract_archive"
	RemoteExtractMember  = "cli.remote.extract_member"
	RemoteInterrupted    = "cli.remote.interrupted"
	RemoteNoRemote       = "cli.remote.no_remote"
	RemotePackAgent      = "cli.remote.pack_agent"
	RemoteStageAgent     = "cli.remote.stage_agent"
	RemoteUnavailable    = "cli.remote.unavailable"
	RemoteUnsafeMember   = "cli.remote.unsafe_member"
)

func remoteKeys() map[Key][]string {
	return map[Key][]string{
		RemoteExtractArchive: {ParamVaultPath},
		RemoteExtractMember:  {ParamMember},
		RemoteInterrupted:    nil,
		RemoteNoRemote:       nil,
		RemotePackAgent:      {ParamName},
		RemoteStageAgent:     {ParamName},
		RemoteUnavailable:    {ParamAttempts, ParamElapsed},
		RemoteUnsafeMember:   {ParamMember, ParamRoot},
	}
}
