package clitext

// Keys of the failures of a remote session.
const (
	RemoteExtractArchive = "cli.remote.extract_archive"
	RemoteExtractMember  = "cli.remote.extract_member"
	RemoteInterrupted    = "cli.remote.interrupted"
	RemoteNoInstance     = "cli.remote.no_instance"
	RemoteNoRemote       = "cli.remote.no_remote"
	RemotePackAgent      = "cli.remote.pack_agent"
	RemoteRivalMemories  = "cli.remote.rival_memories"
	RemoteStageAgent     = "cli.remote.stage_agent"
	RemoteUnavailable    = "cli.remote.unavailable"
	RemoteUnsafeMember   = "cli.remote.unsafe_member"
)

// Parameters of the refusal of two memories that announce themselves at once.
const (
	ParamFirst  = "First"
	ParamSecond = "Second"
)

func remoteKeys() map[Key][]string {
	return map[Key][]string{
		RemoteExtractArchive: {ParamVaultPath},
		RemoteExtractMember:  {ParamMember},
		RemoteInterrupted:    nil,
		RemoteNoInstance:     {ParamInstance},
		RemoteNoRemote:       nil,
		RemotePackAgent:      {ParamName},
		RemoteRivalMemories:  {ParamFirst, ParamSecond},
		RemoteStageAgent:     {ParamName},
		RemoteUnavailable:    {ParamAttempts, ParamElapsed},
		RemoteUnsafeMember:   {ParamMember, ParamRoot},
	}
}
