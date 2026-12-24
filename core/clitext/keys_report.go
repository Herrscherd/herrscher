package clitext

// Keys of the refusals of a report.
const (
	ReportRefused = "cli.report.refused"
	ReportWrap    = "cli.report.wrap"
)

func reportKeys() map[Key][]string {
	return map[Key][]string{
		ReportRefused: nil,
		ReportWrap:    nil,
	}
}
