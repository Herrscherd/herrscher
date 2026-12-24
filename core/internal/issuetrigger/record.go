package issuetrigger

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Watch is how far one issue filter of a repository has been read. Since is the
// instant the next read starts from, inclusive; Revision is the forge's version of the
// listing that read produced, valid only while Since is unchanged.
type Watch struct {
	Since    time.Time          `json:"since,omitzero"`
	Revision contracts.Revision `json:"revision,omitempty"`
}

// SameAs reports whether both watches stand at the same instant and the same revision.
func (w Watch) SameAs(other Watch) bool {
	return w.Since.Equal(other.Since) && w.Revision == other.Revision
}

// Taken is an issue taken for session Session at At, with its task boxes, its seed state and its session identity.
type Taken struct {
	Number      int       `json:"number"`
	Session     string    `json:"session"`
	At          time.Time `json:"at,omitzero"`
	Read        bool      `json:"read,omitempty"`
	Checked     int       `json:"checked,omitempty"`
	Total       int       `json:"total,omitempty"`
	Seeded      bool      `json:"seeded,omitempty"`
	Failures    int       `json:"failures,omitempty"`
	Incarnation string    `json:"incarnation,omitempty"`
}

func (t Taken) settled() bool { return t.Seeded || t.Failures >= maxSeedFailures }

// Record is the issue trigger record of one repository: a watch per filter
// and the bounded list of issues already taken, newest last.
type Record struct {
	Repo    string           `json:"repo"`
	Watches map[string]Watch `json:"watches,omitempty"`
	Taken   []Taken          `json:"taken,omitempty"`
}
