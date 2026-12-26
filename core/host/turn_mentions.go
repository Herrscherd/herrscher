package host

import (
	"context"
	"errors"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

var errMentionPlaceUnknown = errors.New("mention place unknown")

type mentionFacts interface {
	MentionFacts(ctx context.Context, mentions []sessionforge.Mention, locate func(ctx context.Context, place string) (string, error)) []contracts.TurnMention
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
	workspaces := recordedWorkspaces{store: t.store}
	own := t.store.SessionProjectName(session)
	return t.mentionReads.MentionFacts(asAuthor(ctx, inbound), mentions, func(ctx context.Context, place string) (string, error) {
		target, ok := mentionTarget(workspaces.Projects(), own, place)
		if !ok {
			return "", errMentionPlaceUnknown
		}
		return worktree.LocateRepository(ctx, workspaces, target)
	})
}

func asAuthor(ctx context.Context, inbound contracts.Inbound) context.Context {
	gateway := inbound.Conversation.Gateway
	if gateway == "" || inbound.AuthorID == "" || inbound.AuthorID == authz.LocalPersonID {
		return ctx
	}
	return authz.WithPrincipal(ctx, authz.Principal{ID: gateway + ":" + inbound.AuthorID})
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
