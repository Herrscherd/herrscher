package clitext

// Notices of the session creation verb.
const (
	SessionCreateBranchShared       = "cli.session.create.branch_shared"
	SessionCreateBranchNeedsProject = "cli.session.create.branch_needs_project"
	SessionCreateBranchKept         = "cli.session.create.branch_kept"
)

func sessionCreateBaseKeys() map[Key][]string {
	return map[Key][]string{
		SessionCreateBranchShared:       {ParamBranch},
		SessionCreateBranchNeedsProject: nil,
		SessionCreateBranchKept:         {ParamBranch},
	}
}
