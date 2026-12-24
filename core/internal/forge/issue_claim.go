package forge

// IssueClaim is an issue that a session opened, with its task boxes as last read when Read is set.
type IssueClaim struct {
	Repo    string
	Number  int
	Session string
	Read    bool
	Checked int
	Total   int
}
