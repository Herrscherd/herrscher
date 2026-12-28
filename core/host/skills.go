package host

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary/skillcmd"
	"github.com/Herrscherd/herrscher/core/internal/skillrepo"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/core/statedir"
)

const (
	skillLibraryDir = "skill-library"
	skillRepoDir    = "skill-repos"
)

func skillRepoService(store *state.State) *skillrepo.Service {
	return skillrepo.NewService(skillLibraryOf(store), filepath.Join(filepath.Dir(statePathOf(store)), skillRepoDir), skillrepo.DefaultLimits(), nil)
}

func skillDeskOf(store *state.State) *skilllibrary.Desk {
	return skilllibrary.NewDesk(skilllibrary.Needs{
		Library: skillLibraryOf(store),
		Circles: skillCircles{store: store},
		Uses:    store,
		Agents:  agentHomes{},
	})
}

func skillReviewRights(store *state.State) func() (skilllibrary.Permit, error) {
	return func() (skilllibrary.Permit, error) {
		actor, err := store.ActorOfPrincipal(authz.LocalPrincipal)
		if err != nil {
			return nil, err
		}
		_, change := skillDeskOf(store).Permits(actor)
		return change, nil
	}
}

func skillFamily(messages *clitext.Messages, lang languageSource, store *state.State, source memorylink.Source) (contracts.FamilyNode, error) {
	circles := skillCircles{store: store}
	return skillcmd.Family(skillcmd.Needs{
		Messages: messages,
		Language: lang,
		Desk:     skillDeskOf(store),
		Acting: func(ctx context.Context) (authz.Actor, error) {
			return accessview.Of(store).Actor(authz.PrincipalFrom(ctx))
		},
		Sessions: skillSessions{statePath: statePathOf(store)},
		Lend:     memorylink.Lend(source),
		Settings: skillSettings,
		Projects: circles,
		Repos:    skillRepoService(store),
		Openings: SkillOpeningsReader(statePathOf(store)),
		Budgets: func(agent string) (skills.Budget, error) {
			return storedSkillBudget(statedir.DefaultAgents(), agent)
		},
		Clock: time.Now,
	})
}

func skillLibraryRoot(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), skillLibraryDir)
}

func skillLibraryOf(store *state.State) *skilllibrary.Library {
	return skilllibrary.Open(skillLibraryRoot(statePathOf(store)), nil)
}

func statePathOf(store *state.State) string {
	if store == nil {
		return ""
	}
	return store.Path()
}

func skillSettings() skillcmd.Settings {
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		slog.Default().Warn("skill config unreadable; no skill is offered and no configured root is listed", "err", err)
		return skillcmd.Settings{}
	}
	return skillcmd.Settings{Offered: cfg.SkillsOn(), Roots: cfg.SkillRoots()}
}

type agentHomes struct{}

func (agentHomes) Has(name string) bool {
	_, known := agent.NewStore(statedir.DefaultAgents()).Get(name)
	return known
}

type skillSessions struct {
	statePath string
}

func (s skillSessions) SessionSkills(session string) (skilllibrary.SessionSkills, bool, error) {
	return sessionSkillsOf(s.statePath, session)
}

type skillCircles struct {
	store *state.State
}

func (c skillCircles) Reads(actor authz.Actor, owner skilllibrary.Owner) bool {
	return c.holds(actor, owner, projects.RoleRead, organisation.RoleMember)
}

func (c skillCircles) Writes(actor authz.Actor, owner skilllibrary.Owner) bool {
	return c.holds(actor, owner, projects.RoleWrite, organisation.RoleAdmin)
}

func (c skillCircles) holds(actor authz.Actor, owner skilllibrary.Owner, inProject projects.Role, inOrg organisation.Role) bool {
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

func (c skillCircles) ProjectID(name string) (string, bool) {
	project, known := c.store.FindProject(name)
	return project.ID, known
}

func (c skillCircles) ProjectName(id string) (string, bool) {
	return c.store.ProjectNameByID(id)
}

// SkillsHiddenReader returns the reader of the library skills the session named session must not load in dir, resolving its agent and parent from the state on every turn.
func SkillsHiddenReader(statePath, dir, session string) bridge.HiddenReader {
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

func leaveOrgHoldingSkills(ctx context.Context, messages *clitext.Messages, store *state.State, org, person string) error {
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerOrg, org)
	if err != nil {
		return organisation.Unknown(org)
	}
	var held skilllibrary.Holdings
	err = skillLibraryOf(store).HoldingsOf(ctx, owner, func(found skilllibrary.Holdings) error {
		held = found
		return store.LeaveOrg(org, person, found.MayHold())
	})
	if errors.Is(err, organisation.ErrOwnsSkills) {
		return orgSkillsError(messages, isLocalOperator(ctx, store), org, held, err)
	}
	return err
}

func isLocalOperator(ctx context.Context, store *state.State) bool {
	actor, err := accessview.Of(store).Actor(authz.PrincipalFrom(ctx))
	return err == nil && actor.IsLocal()
}

func orgSkillsError(messages *clitext.Messages, local bool, org string, held skilllibrary.Holdings, cause error) error {
	key, params := clitext.Key(clitext.OrgOwnsSkills), clitext.Params{clitext.ParamName: org}
	unreadable := held.Unreadable()
	switch {
	case held.Owned() || len(unreadable) == 0:
	case local:
		key, params[clitext.ParamSkills] = clitext.OrgSkillUnreadable, strings.Join(unreadable, ", ")
	default:
		key = clitext.OrgSkillUnreadableHidden
	}
	return messages.Failure(i18n.English, cause, key, clitext.Printable(params))
}
