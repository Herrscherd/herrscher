package clitext

// Keys of the failures declared as message errors by the project and gateway commands.
const (
	ProjectRepoNotInProject = "cli.project.repo_not_in_project"
	ProjectRepoAmbiguous    = "cli.project.repo_ambiguous"
	ProjectRepoNotFound     = "cli.project.repo_not_found"
	ProjectNoRepo           = "cli.project.no_repo"
	GatewayHasNoChannels    = "cli.host.fault.gateway_no_channels"
)

func sentinelDeclarations() map[Key][]string {
	return map[Key][]string{
		ProjectRepoNotInProject: nil,
		ProjectRepoAmbiguous:    nil,
		ProjectRepoNotFound:     nil,
		ProjectNoRepo:           nil,
		GatewayHasNoChannels:    nil,
	}
}
