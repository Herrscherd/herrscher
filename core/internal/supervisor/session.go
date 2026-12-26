package supervisor

// Session is what the supervisor needs to know about a session to run its bridge. Dir is the folder the bridge runs in, on Host when it names one, and Worktree is set only when the session owns that folder. Incarnation tells two sessions apart that carried the same name in turn.
type Session struct {
	Name             string
	Incarnation      string
	ChannelID        string
	Host             string
	Dir              string
	Worktree         string
	Command          string
	Project          string
	ProjectPinned    bool
	Agent            string
	Backend          string
	Vendor           string
	Account          string
	Model            string
	Extractor        string
	Journal          string
	ConsolidateEvery int
	ResumeToken      string
	Approvals        string
}
