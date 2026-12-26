package transcripts

// Outcome says where the last turn of a transcript ended.
type Outcome string

// OutcomeReplied, OutcomeInterrupted and OutcomeOpen are the outcomes of a last turn.
const (
	OutcomeReplied     Outcome = "replied"
	OutcomeInterrupted Outcome = "interrupted"
	OutcomeOpen        Outcome = "open"
)

// Outcomes lists every outcome of a last turn.
func Outcomes() []Outcome {
	return []Outcome{OutcomeReplied, OutcomeInterrupted, OutcomeOpen}
}
