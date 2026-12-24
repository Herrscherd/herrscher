package clitext

// Keys of the refusals and the notices of a seed.
const (
	SeedConsolidate     = "cli.seed.consolidate"
	SeedLateEvent       = "cli.seed.late_event"
	SeedLateResume      = "cli.seed.late_resume"
	SeedLateTranscript  = "cli.seed.late_transcript"
	SeedLateUsage       = "cli.seed.late_usage"
	SeedTimeoutAboveCap = "cli.seed.timeout_above_cap"
)

func seedKeys() map[Key][]string {
	return map[Key][]string{
		SeedConsolidate:     {ParamElapsed, ParamName},
		SeedLateEvent:       {ParamName},
		SeedLateResume:      {ParamName},
		SeedLateTranscript:  {ParamName},
		SeedLateUsage:       {ParamName},
		SeedTimeoutAboveCap: {ParamMax, ParamSource, ParamValue},
	}
}
