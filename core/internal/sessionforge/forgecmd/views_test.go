package forgecmd_test

type statusJSON struct {
	Number     int    `json:"number"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	State      string `json:"state"`
	Merge      string `json:"merge"`
	Head       string `json:"head"`
	Base       string `json:"base"`
	Unrecorded bool   `json:"unrecorded"`
}

type checkJSON struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"url"`
}

type threadJSON struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Resolved bool   `json:"resolved"`
	Comments []struct {
		Author   string `json:"author"`
		Body     string `json:"body"`
		Reviewer bool   `json:"reviewer"`
	} `json:"comments"`
}

type reviewerJSON struct {
	Account string `json:"account"`
	State   string `json:"state"`
	Stale   bool   `json:"stale"`
}

type reviewersJSON struct {
	Known     bool           `json:"known"`
	Reviewers []reviewerJSON `json:"reviewers"`
}

type commitsJSON struct {
	Commits []struct {
		SHA    string `json:"sha"`
		Title  string `json:"title"`
		Author string `json:"author"`
	} `json:"commits"`
	Next string `json:"next"`
}

type inboxJSON struct {
	Host         string `json:"host"`
	Session      string `json:"session"`
	Number       int    `json:"number"`
	URL          string `json:"url"`
	Draft        bool   `json:"draft"`
	Merge        string `json:"merge"`
	Checks       string `json:"checks"`
	Author       string `json:"author"`
	LatestReview string `json:"latestReview"`
	AwaitsUser   bool   `json:"awaitsUser"`
}

type issueJSON struct {
	Number int      `json:"number"`
	Title  string   `json:"title"`
	State  string   `json:"state"`
	URL    string   `json:"url"`
	Labels []string `json:"labels"`
	Body   string   `json:"body"`
}

type issuesJSON struct {
	Issues     []issueJSON `json:"issues"`
	Truncated  bool        `json:"truncated"`
	SentInFull bool        `json:"sentInFull,omitempty"`
}
