package clitext

const (
	AddDeadline  = "cli.add.deadline"
	AddCancelled = "cli.add.cancelled"
	AddCleanup   = "cli.add.cleanup"
)

func addKeys() map[Key][]string {
	return map[Key][]string{
		AddDeadline:  {ParamLimit},
		AddCancelled: nil,
		AddCleanup:   {ParamCleanup},
	}
}
