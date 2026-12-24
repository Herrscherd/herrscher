package clitext

// Keys of the provisioning failures.
const (
	ProvisionSmoke    = "cli.provision.smoke"
	ProvisionDeadline = "cli.provision.deadline"
)

func provisionKeys() map[Key][]string {
	return map[Key][]string{
		ProvisionSmoke:    {ParamHost},
		ProvisionDeadline: {ParamLimit},
	}
}
