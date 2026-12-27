package host

import (
	"context"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type mentionFacts interface {
	MentionFacts(ctx context.Context, mentions []sessionforge.Mention, locate func(ctx context.Context, place string) (string, bool)) []contracts.TurnMention
}

func (t *sessionTable) mentionsOf(session string) func(context.Context, contracts.Inbound) []contracts.TurnMention {
	return func(ctx context.Context, inbound contracts.Inbound) []contracts.TurnMention {
		return t.readMentions(ctx, session, inbound)
	}
}

func (t *sessionTable) readMentions(ctx context.Context, session string, inbound contracts.Inbound) []contracts.TurnMention {
	mentions := sessionforge.MentionsIn(inbound.Text)
	if len(mentions) == 0 || t.mentionReads == nil || t.store == nil {
		return nil
	}
	reader, known := asAuthor(ctx, inbound)
	if !known {
		return nil
	}
	workspaces := workplaceview.Workspaces{Store: t.store}
	own := t.store.SessionProjectName(session)
	return t.mentionReads.MentionFacts(reader, mentions, func(ctx context.Context, place string) (string, bool) {
		target, ok := mentionTarget(workspaces.Projects(), own, place)
		if !ok {
			return "", false
		}
		repoDir, err := worktree.LocateRepository(ctx, workspaces, target)
		return repoDir, err == nil
	})
}

func asAuthor(ctx context.Context, inbound contracts.Inbound) (context.Context, bool) {
	gateway := inbound.Conversation.Gateway
	if gateway == "" || inbound.AuthorID == authz.LocalPersonID {
		return ctx, true
	}
	if inbound.AuthorID == "" {
		return ctx, false
	}
	return authz.WithPrincipal(ctx, authz.Principal{ID: gateway + ":" + inbound.AuthorID}), true
}

func mentionTarget(known []worktree.Project, own, place string) (worktree.Target, bool) {
	if place == "" {
		return ownMentionTarget(known, own)
	}
	for _, project := range known {
		if len(project.Repositories) > 1 {
			if slices.Contains(project.Repositories, place) {
				return worktree.Target{Project: project.Name, Repository: place}, true
			}
			continue
		}
		if project.Name == place || slices.Contains(project.Repositories, place) {
			return worktree.Target{Project: project.Name}, true
		}
	}
	return worktree.Target{}, false
}

func ownMentionTarget(known []worktree.Project, own string) (worktree.Target, bool) {
	for _, project := range known {
		if project.Name == own && len(project.Repositories) > 1 {
			return worktree.Target{Project: own, Repository: project.Repositories[0]}, true
		}
	}
	return worktree.Target{Project: own}, own != ""
}
