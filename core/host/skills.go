package host

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary/skillcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/core/statedir"
)

func skillFamily(messages *clitext.Messages, lang languageSource, store *state.State, source memorylink.Source) (command.FamilyNode, error) {
	circles := skillview.CirclesOf(store)
	return skillcmd.Family(skillcmd.Needs{
		Messages: messages,
		Language: lang,
		Desk:     skillview.DeskOf(store),
		Acting: func(ctx context.Context) (authz.Actor, error) {
			return accessview.Of(store).Actor(authz.PrincipalFrom(ctx))
		},
		Sessions: skillview.SessionsIn(store.Path()),
		Lend:     memorylink.Lend(source),
		Settings: skillSettings,
		Projects: circles,
		Repos:    skillview.Repos(store),
		Openings: skillview.OpeningsReader(store.Path()),
		Budgets: func(agent string) (skills.Budget, error) {
			return agentlaunch.SkillBudget(statedir.DefaultAgents(), agent)
		},
		Clock:    time.Now,
		Hostname: os.Hostname,
		Folders:  func() []skillcmd.ProjectFolder { return localProjectFolders(store) },
		Engines:  agentEngines,
	})
}

func agentEngines() []skillcmd.AgentEngine {
	return engineList(plugin.Default.Backends())
}

func engineList(plugins []plugin.Plugin) []skillcmd.AgentEngine {
	var engines []skillcmd.AgentEngine
	for idx := range plugins {
		registered := &plugins[idx]
		if registered.Declaration == nil {
			continue
		}
		engines = append(engines, skillcmd.AgentEngine{
			Provider:  registered.Manifest.Kind,
			Name:      registered.Manifest.DisplayName,
			SkillsDir: registered.Declaration.SkillsDir,
		})
	}
	return engines
}

func localProjectFolders(store *state.State) []skillcmd.ProjectFolder {
	return localFolders(store.WorkspaceRoot(), store.SnapshotProjects())
}

func localFolders(root string, list []projects.Project) []skillcmd.ProjectFolder {
	if root == "" {
		return nil
	}
	var folders []skillcmd.ProjectFolder
	for idx := range list {
		project := &list[idx]
		if len(project.Hosts) != 0 {
			continue
		}
		folders = append(folders, skillcmd.ProjectFolder{Project: project.Name, Dir: projects.RepoDirectory(root, project.Name)})
	}
	return folders
}

func skillSettings() skillcmd.Settings {
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		slog.Default().Warn("skill config unreadable; no skill is offered and no configured root is listed", "err", err)
		return skillcmd.Settings{}
	}
	return skillcmd.Settings{Offered: cfg.SkillsOn(), Roots: cfg.SkillRoots()}
}

func leaveOrgHoldingSkills(ctx context.Context, messages *clitext.Messages, store *state.State, org, person string) error {
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerOrg, org)
	if err != nil {
		return organisation.Unknown(org)
	}
	var held skilllibrary.Holdings
	err = skillview.LibraryOf(store).HoldingsOf(ctx, owner, func(found skilllibrary.Holdings) error {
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
