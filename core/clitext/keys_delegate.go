package clitext

// Keys of the refusals of a delegation.
const (
	DelegateEmptySlashRole   = "cli.delegate.empty_slash_role"
	DelegateModelMismatch    = "cli.delegate.model_mismatch"
	DelegateModelWithoutRole = "cli.delegate.model_without_role"
	DelegateNoAgentName      = "cli.delegate.no_agent_name"
	DelegateNoVendor         = "cli.delegate.no_vendor"
	DelegateRole             = "cli.delegate.role"
	DelegateRoleConflict     = "cli.delegate.role_conflict"
	DelegateUnknownRole      = "cli.delegate.unknown_role"
	DelegateWrap             = "cli.delegate.wrap"
)

func delegateKeys() map[Key][]string {
	return map[Key][]string{
		DelegateEmptySlashRole:   {ParamAgent},
		DelegateModelMismatch:    {ParamAgent, ParamMapped, ParamRequested, ParamRole},
		DelegateModelWithoutRole: {ParamAgent, ParamModel},
		DelegateNoAgentName:      nil,
		DelegateNoVendor:         {ParamAgent, ParamModel, ParamRole},
		DelegateRole:             {ParamModel, ParamName, ParamRole},
		DelegateRoleConflict:     {ParamAgent, ParamRole, ParamSlash},
		DelegateUnknownRole:      {ParamAgent, ParamRole},
		DelegateWrap:             nil,
	}
}
