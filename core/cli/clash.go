package cli

import "strconv"

// ContributedClashError refuses a command whose path overlaps a contributed command already registered.
type ContributedClashError struct {
	Path     []string
	Existing []string
}

func (e *ContributedClashError) Error() string {
	return "cli: contributed clash " + strconv.Quote(key(e.Path)) + " with " + strconv.Quote(key(e.Existing))
}
