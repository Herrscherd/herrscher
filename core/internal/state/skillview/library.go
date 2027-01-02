// Package skillview answers what the skill library needs from the state: who reads and changes a skill, the skills of a session, their projection and their openings.
package skillview

import (
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skillrepo"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/statedir"
)

const (
	libraryDir = "skill-library"
	repoDir    = "skill-repos"
)

// Repos returns the service that follows the skill repositories of store.
func Repos(store *state.State) *skillrepo.Service {
	return skillrepo.NewService(LibraryOf(store), filepath.Join(filepath.Dir(store.Path()), repoDir), skillrepo.DefaultLimits(), nil)
}

// DeskOf returns the desk that applies the rights store gives on the skill library.
func DeskOf(store *state.State) *skilllibrary.Desk {
	return skilllibrary.NewDesk(skilllibrary.Needs{
		Library: LibraryOf(store),
		Circles: Circles{store: store},
		Uses:    store,
		Agents:  agentHomes{},
	})
}

// ReviewRights returns what the local operator may change in the skill library of store.
func ReviewRights(store *state.State) func() (skilllibrary.Permit, error) {
	return func() (skilllibrary.Permit, error) {
		actor, err := store.ActorOfPrincipal(authz.LocalPrincipal)
		if err != nil {
			return nil, err
		}
		_, change := DeskOf(store).Permits(actor)
		return change, nil
	}
}

// LibraryRoot is the folder of the skill library beside the state file at statePath.
func LibraryRoot(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), libraryDir)
}

// LibraryOf opens the skill library of store.
func LibraryOf(store *state.State) *skilllibrary.Library {
	return skilllibrary.Open(LibraryRoot(store.Path()), nil)
}

type agentHomes struct{}

func (agentHomes) Has(name string) bool {
	_, known := agent.NewStore(statedir.DefaultAgents()).Get(name)
	return known
}

// Sessions reads the skills of the sessions of one state file.
type Sessions struct {
	statePath string
}

// SessionsIn reads the skills of the sessions of the state file at statePath.
func SessionsIn(statePath string) Sessions { return Sessions{statePath: statePath} }

// SessionSkills returns the skills of the session named session, and whether the state knows it.
func (s Sessions) SessionSkills(session string) (skilllibrary.SessionSkills, bool, error) {
	return sessionSkillsOf(s.statePath, session)
}

// AgentOf returns the agent the state gives the session named session, or an empty name when the session is unknown or has none.
func (s Sessions) AgentOf(session string) (string, error) {
	live, err := state.ReadState(s.statePath)
	if err != nil {
		return "", err
	}
	found, known := live.FindSession(session)
	if !known {
		return "", nil
	}
	return found.Agent, nil
}

// Circles tells who reads and changes the skills of a person, a project or an organisation.
type Circles struct {
	store *state.State
}

// CirclesOf reads the circles of store.
func CirclesOf(store *state.State) Circles { return Circles{store: store} }

// Reads reports whether actor may read the skills of owner.
func (c Circles) Reads(actor authz.Actor, owner skilllibrary.Owner) bool {
	return c.holds(actor, owner, projects.RoleRead, organisation.RoleMember)
}

// Writes reports whether actor may change the skills of owner.
func (c Circles) Writes(actor authz.Actor, owner skilllibrary.Owner) bool {
	return c.holds(actor, owner, projects.RoleWrite, organisation.RoleAdmin)
}

func (c Circles) holds(actor authz.Actor, owner skilllibrary.Owner, inProject projects.Role, inOrg organisation.Role) bool {
	switch owner.Kind() {
	case skilllibrary.OwnerPerson:
		return owner.ID() == actor.Person
	case skilllibrary.OwnerProject:
		name, known := c.store.ProjectNameByID(owner.ID())
		return known && c.store.RequireProjectRole(name, actor, inProject) == nil
	case skilllibrary.OwnerOrg:
		return c.store.RequireOrgRole(owner.ID(), actor.Person, inOrg) == nil
	}
	return false
}

// ProjectID returns the identifier of the project named name.
func (c Circles) ProjectID(name string) (string, bool) {
	project, known := c.store.FindProject(name)
	return project.ID, known
}

// ProjectName returns the name of the project identified by id.
func (c Circles) ProjectName(id string) (string, bool) {
	return c.store.ProjectNameByID(id)
}

// Hidden returns the reader of the library skills the session named session must not load in dir, resolving its agent and parent from the state on every turn.
func Hidden(statePath, dir, session string) bridge.HiddenReader {
	return func() (map[string]bool, error) {
		live, err := state.ReadState(statePath)
		if err != nil {
			return nil, err
		}
		standings, err := sessionStandings(skilllibrary.Standings, statePath, dir, session, live)
		if standings == nil {
			return nil, err
		}
		return skilllibrary.Hidden(standings, live.SkillNamesInUse()), err
	}
}
