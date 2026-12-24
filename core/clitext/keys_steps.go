package clitext

// Message keys of the step report a multi-step command prints when it stops.
const (
	StepRow               = "cli.steps.row"
	StepStopped           = "cli.steps.stopped"
	StepStateDone         = "cli.steps.state.done"
	StepStateFailed       = "cli.steps.state.failed"
	StepStateSkipped      = "cli.steps.state.skipped"
	HostAddStepValidate   = "cli.host.add.step.validate"
	HostAddStepReach      = "cli.host.add.step.reach"
	HostAddStepKey        = "cli.host.add.step.key"
	HostAddStepKnownHosts = "cli.host.add.step.known_hosts"
	HostAddStepProvision  = "cli.host.add.step.provision"
	HostAddStepRegister   = "cli.host.add.step.register"
)

// ParamStep names the step a step report row or stop line refers to.
const ParamStep = "Step"

func stepKeys() map[Key][]string {
	return map[Key][]string{
		StepRow:               {ParamStep, ParamState},
		StepStopped:           {ParamStep},
		StepStateDone:         nil,
		StepStateFailed:       nil,
		StepStateSkipped:      nil,
		HostAddStepValidate:   nil,
		HostAddStepReach:      nil,
		HostAddStepKey:        nil,
		HostAddStepKnownHosts: nil,
		HostAddStepProvision:  nil,
		HostAddStepRegister:   nil,
	}
}
