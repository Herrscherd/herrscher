package state

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

// SetProjectAbbrev sets the abbreviation of project on behalf of actor, who must administer it. The zero Abbrev clears it.
func (s *State) SetProjectAbbrev(project string, abbrev projects.Abbrev, actor authz.Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		target.SetAbbrev(abbrev, actor, now)
		return nil
	})
}
