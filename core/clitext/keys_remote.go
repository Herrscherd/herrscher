package clitext

// Keys of the failures of a remote session.
const (
	RemoteAccountUnsupported    = "cli.remote.account_unsupported"
	RemoteExtractArchive        = "cli.remote.extract_archive"
	RemoteExtractMember         = "cli.remote.extract_member"
	RemoteGatewayEnvUnsupported = "cli.remote.gateway_env_unsupported"
	RemoteNoRemote              = "cli.remote.no_remote"
	RemotePackAgent             = "cli.remote.pack_agent"
	RemoteStageAgent            = "cli.remote.stage_agent"
	RemoteUnavailable           = "cli.remote.unavailable"
	RemoteUnsafeMember          = "cli.remote.unsafe_member"
)

func remoteKeys() map[Key][]string {
	return map[Key][]string{
		RemoteAccountUnsupported:    {ParamVaultAccount},
		RemoteExtractArchive:        {ParamVaultPath},
		RemoteExtractMember:         {ParamMember},
		RemoteGatewayEnvUnsupported: {ParamModel},
		RemoteNoRemote:              {ParamCategory},
		RemotePackAgent:             {ParamName},
		RemoteStageAgent:            {ParamName},
		RemoteUnavailable:           {ParamAttempts, ParamCategory, ParamElapsed},
		RemoteUnsafeMember:          {ParamMember, ParamRoot},
	}
}
