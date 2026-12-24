package clitext

const (
	CheckpointIndex        = "cli.checkpoint.index"
	CheckpointRewindResume = "cli.checkpoint.rewind_resume"
)

func checkpointKeys() map[Key][]string {
	return map[Key][]string{
		CheckpointIndex:        {ParamGot},
		CheckpointRewindResume: {ParamName},
	}
}
