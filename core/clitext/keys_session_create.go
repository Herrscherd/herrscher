package clitext

// Notices of the session creation verb.
const (
	SessionCreateBranchShared       = "cli.session.create.branch_shared"
	SessionCreateBranchNeedsProject = "cli.session.create.branch_needs_project"
	SessionCreateBranchKept         = "cli.session.create.branch_kept"
	SessionHintName                 = "cli.session.hint.name"
	SessionHintConsolidate          = "cli.session.hint.consolidate"
	SessionHintChoice               = "cli.session.hint.choice"
	SessionHintParent               = "cli.session.hint.parent"
	SessionHintGateways             = "cli.session.hint.gateways"
)

func sessionCreateBaseKeys() map[Key][]string {
	return map[Key][]string{
		SessionCreateBranchShared:       {ParamBranch},
		SessionCreateBranchNeedsProject: nil,
		SessionCreateBranchKept:         {ParamBranch},
		SessionHintName:                 nil,
		SessionHintConsolidate:          nil,
		SessionHintChoice:               {ParamChoices},
		SessionHintParent:               {ParamName},
		SessionHintGateways:             nil,
	}
}
