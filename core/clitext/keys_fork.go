package clitext

// Keys of the outcomes of a fork.
const (
	ForkCheckpointNotApplied = "cli.fork.checkpoint_not_applied"
	ForkFailed               = "cli.fork.failed"
	ForkNotResumed           = "cli.fork.not_resumed"
	ForkNotTaken             = "cli.fork.not_taken"
)

func forkKeys() map[Key][]string {
	return map[Key][]string{
		ForkCheckpointNotApplied: {ParamName, ParamPosition},
		ForkFailed:               {ParamName},
		ForkNotResumed:           {ParamName},
		ForkNotTaken:             {ParamName, ParamPosition},
	}
}
