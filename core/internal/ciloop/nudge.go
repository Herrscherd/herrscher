package ciloop

// Nudge is what the host last told the agent of a session about the checks of its pull
// request: the number of that request, how many fix attempts were spent on it, and the head
// commit the last message named.
type Nudge struct {
	Number   int
	Attempts int
	Head     string
}
