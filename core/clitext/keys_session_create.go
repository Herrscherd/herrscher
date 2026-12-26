package clitext

// Notices of the session creation verb.
const (
	SessionCreateBaseIgnored        = "cli.session.create.base_ignored"
	SessionCreateBaseIgnoredShared  = "cli.session.create.base_ignored_shared"
	SessionCreateBranchShared       = "cli.session.create.branch_shared"
	SessionCreateBranchNeedsProject = "cli.session.create.branch_needs_project"
	SessionCreateBranchKept         = "cli.session.create.branch_kept"
)

func sessionCreateBaseKeys() map[Key][]string {
	return map[Key][]string{
		SessionCreateBaseIgnored:        {ParamRef},
		SessionCreateBaseIgnoredShared:  {ParamRef},
		SessionCreateBranchShared:       {ParamBranch},
		SessionCreateBranchNeedsProject: nil,
		SessionCreateBranchKept:         {ParamBranch},
	}
}
