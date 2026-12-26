package clitext

// Keys of the refusals of a model or of an effort.
const (
	ModelBackendDisabled   = "cli.model.backend_disabled"
	ModelBackendMismatch   = "cli.model.backend_mismatch"
	ModelEffortNeedsModel  = "cli.model.effort_needs_model"
	ModelEffortNone        = "cli.model.effort_none"
	ModelEffortSet         = "cli.model.effort_set"
	ModelEffortUnsupported = "cli.model.effort_unsupported"
	ModelUnknown           = "cli.model.unknown"
	ModelUnknownSignedOut  = "cli.model.unknown_signed_out"
)

func modelKeys() map[Key][]string {
	return map[Key][]string{
		ModelBackendDisabled:   {ParamCommand, ParamVendor},
		ModelBackendMismatch:   {ParamModel, ParamOwner, ParamRequested},
		ModelEffortNeedsModel:  {ParamEffort},
		ModelEffortNone:        {ParamModel},
		ModelEffortSet:         nil,
		ModelEffortUnsupported: {ParamEffort, ParamModel, ParamOffered},
		ModelUnknown:           {ParamModel, ParamPolicy},
		ModelUnknownSignedOut:  {ParamLogins, ParamModel, ParamPolicy},
	}
}
