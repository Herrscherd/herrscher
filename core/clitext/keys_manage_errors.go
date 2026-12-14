package clitext

// ManageErr keys name the failures of the manage commands, each one a message of the catalogue.
const (
	ManageErrUnknownPlugin       = "cli.manage.err.unknown_plugin"
	ManageErrAmbiguousPlugin     = "cli.manage.err.ambiguous_plugin"
	ManageErrRemoveVersion       = "cli.manage.err.remove_version"
	ManageErrNoHostModule        = "cli.manage.err.no_host_module"
	ManageErrNotCompiledIn       = "cli.manage.err.not_compiled_in"
	ManageErrMarkerNotFound      = "cli.manage.err.marker_not_found"
	ManageErrDuplicateMarker     = "cli.manage.err.duplicate_marker"
	ManageErrMarkerOrder         = "cli.manage.err.marker_order"
	ManageErrNotModulePath       = "cli.manage.err.not_module_path"
	ManageErrNoGatewayCreds      = "cli.manage.err.no_gateway_creds"
	ManageErrIncompleteCreds     = "cli.manage.err.incomplete_creds"
	ManageErrUnknownAction       = "cli.manage.err.unknown_action"
	ManageErrUnknownSection      = "cli.manage.err.unknown_section"
	ManageErrNeedsTerminal       = "cli.manage.err.needs_terminal"
	ManageErrStackTakesNoSection = "cli.manage.err.stack_takes_no_section"
	ManageErrStackFlagNeedsYes   = "cli.manage.err.stack_flag_needs_yes"
	ManageErrInstallAborted      = "cli.manage.err.install_aborted"
	ManageErrStepStillRuns       = "cli.manage.err.step_still_runs"
	ManageErrNoProbeCommand      = "cli.manage.err.no_probe_command"
	ManageErrNoProbeMessage      = "cli.manage.err.no_probe_message"
	ManageErrUnknownKind         = "cli.manage.err.unknown_kind"
	ManageErrInvalidModulePath   = "cli.manage.err.invalid_module_path"
	ManageErrEmptyStack          = "cli.manage.err.empty_stack"
	ManageErrSetupName           = "cli.manage.err.setup_name"
	ManageErrSetupModuleTaken    = "cli.manage.err.setup_module_taken"
	ManageErrSetupHostVariable   = "cli.manage.err.setup_host_variable"
	ManageErrSetupSystemVariable = "cli.manage.err.setup_system_variable"
	ManageErrSetupVariableTaken  = "cli.manage.err.setup_variable_taken"
	ManageErrNoVersions          = "cli.manage.err.no_versions"
)

func manageErrorKeys() map[Key][]string {
	return map[Key][]string{
		ManageErrUnknownPlugin:       nil,
		ManageErrAmbiguousPlugin:     nil,
		ManageErrRemoveVersion:       nil,
		ManageErrNoHostModule:        nil,
		ManageErrNotCompiledIn:       nil,
		ManageErrMarkerNotFound:      nil,
		ManageErrDuplicateMarker:     nil,
		ManageErrMarkerOrder:         nil,
		ManageErrNotModulePath:       nil,
		ManageErrNoGatewayCreds:      nil,
		ManageErrIncompleteCreds:     nil,
		ManageErrUnknownAction:       nil,
		ManageErrUnknownSection:      nil,
		ManageErrNeedsTerminal:       nil,
		ManageErrStackTakesNoSection: nil,
		ManageErrStackFlagNeedsYes:   nil,
		ManageErrInstallAborted:      nil,
		ManageErrStepStillRuns:       nil,
		ManageErrNoProbeCommand:      nil,
		ManageErrNoProbeMessage:      nil,
		ManageErrUnknownKind:         nil,
		ManageErrInvalidModulePath:   nil,
		ManageErrEmptyStack:          nil,
		ManageErrSetupName:           nil,
		ManageErrSetupModuleTaken:    nil,
		ManageErrSetupHostVariable:   nil,
		ManageErrSetupSystemVariable: nil,
		ManageErrSetupVariableTaken:  nil,
		ManageErrNoVersions:          nil,
	}
}
