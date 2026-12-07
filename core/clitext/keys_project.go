package clitext

// Params and notices of the project verbs and of the session attribution to a project and repository.
const (
	ParamProject = "Project"
	ParamRepos   = "Repos"

	CmdHelpSessionSetProject         = "cli.help.cmd.session.set_project"
	CmdParamSessionSetProjectName    = "cli.help.param.session.set_project.name"
	CmdParamSessionSetProjectProject = "cli.help.param.session.set_project.project"
	CmdParamSessionCreateRepo        = "cli.help.param.session.create.repo"
	CmdHelpProjectList               = "cli.help.cmd.project.list"
	CmdHelpProjectShow               = "cli.help.cmd.project.show"
	CmdHelpProjectCreate             = "cli.help.cmd.project.create"
	CmdHelpProjectRepoAdd            = "cli.help.cmd.project.repo_add"
	CmdHelpProjectRepoRemove         = "cli.help.cmd.project.repo_remove"
	CmdParamProjectName              = "cli.help.param.project.name"
	CmdParamProjectProject           = "cli.help.param.project.project"
	CmdParamProjectRepo              = "cli.help.param.project.repo"

	ProjectRow         = "cli.project.row"
	ProjectListEmpty   = "cli.project.list_empty"
	ProjectCreated     = "cli.project.created"
	ProjectRepoAdded   = "cli.project.repo_added"
	ProjectRepoRemoved = "cli.project.repo_removed"
	ProjectRepoAlready = "cli.project.repo_already"
	ProjectNoRepo      = "cli.project.no_repo"
	SessionProjectSet  = "cli.session.project_set"
)

func projectKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpSessionSetProject:         nil,
		CmdParamSessionSetProjectName:    nil,
		CmdParamSessionSetProjectProject: nil,
		CmdParamSessionCreateRepo:        nil,
		CmdHelpProjectList:               nil,
		CmdHelpProjectShow:               nil,
		CmdHelpProjectCreate:             nil,
		CmdHelpProjectRepoAdd:            nil,
		CmdHelpProjectRepoRemove:         nil,
		CmdParamProjectName:              nil,
		CmdParamProjectProject:           nil,
		CmdParamProjectRepo:              nil,
		ProjectRow:                       {ParamName, ParamRepos},
		ProjectListEmpty:                 {},
		ProjectCreated:                   {ParamName},
		ProjectRepoAdded:                 {ParamName, ParamRepo},
		ProjectRepoRemoved:               {ParamName, ParamRepo},
		ProjectRepoAlready:               {ParamRepo, ParamProject},
		ProjectNoRepo:                    {ParamProject},
		SessionProjectSet:                {ParamName, ParamProject},
	}
}
