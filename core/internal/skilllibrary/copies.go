package skilllibrary

import (
	"errors"
	"io/fs"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// RootFault reports a root of the machine that holds skills but cannot be read.
type RootFault struct {
	Root string
	Err  error
}

// FoundCopy is a skill of the library found under a root of the machine, with the state it has beside the library, or the reason its directory cannot be read.
type FoundCopy struct {
	Name  string
	Root  string
	Dir   string
	State ImportState
	Err   error
}

// Copies lists the copies of library skills under the roots of the machine, and the roots that cannot be read.
type Copies struct {
	Found []FoundCopy
	Roots []RootFault
}

// CopiesIn compares every library skill with the copies found under the roots that roots names, each root read once; roots is called only for the local operator. Only the local operator gets copies, as the roots and their paths are the operator's; anyone else gets none. A root that does not exist holds nothing, and a root that cannot be read is reported without failing the others. Nothing is written under the roots.
func (d *Desk) CopiesIn(actor authz.Actor, roots func() []string) (Copies, error) {
	if !actor.IsLocal() {
		return Copies{}, nil
	}
	listed, err := d.needs.Library.scan()
	if err != nil {
		return Copies{}, err
	}
	held := make(map[string]bool, len(listed.skills))
	for _, skill := range listed.skills {
		held[skill.Name()] = true
	}
	var copies Copies
	seen := make(map[string]bool)
	for _, root := range roots() {
		if seen[root] {
			continue
		}
		seen[root] = true
		copies.add(d, actor, root, held)
	}
	return copies, nil
}

func (c *Copies) add(desk *Desk, actor authz.Actor, root string, held map[string]bool) {
	candidates, err := ImportablesIn(root)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		c.Roots = append(c.Roots, RootFault{Root: root, Err: err})
		return
	}
	for _, candidate := range candidates {
		if !held[candidate.Name] {
			continue
		}
		state, compareErr := desk.Compare(actor, candidate)
		c.Found = append(c.Found, FoundCopy{Name: candidate.Name, Root: root, Dir: candidate.Dir, State: state, Err: compareErr})
	}
}
