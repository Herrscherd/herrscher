package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type mentionFacts interface {
	MentionFacts(ctx context.Context, mentions []sessionforge.Mention, locate func(ctx context.Context, place string) (string, bool)) []contracts.TurnMention
}

type mentionReader struct {
	facts mentionFacts
	store *state.State
}

func (r mentionReader) of(session string) func(context.Context, gateway.Inbound) []contracts.TurnMention {
	return func(ctx context.Context, inbound gateway.Inbound) []contracts.TurnMention {
		return r.read(ctx, session, inbound)
	}
}

func (r mentionReader) read(ctx context.Context, session string, inbound gateway.Inbound) []contracts.TurnMention {
	mentions := sessionforge.MentionsIn(inbound.Text)
	if len(mentions) == 0 || r.facts == nil || r.store == nil {
		return nil
	}
	reader, known := asAuthor(ctx, inbound)
	if !known {
		return nil
	}
	workspaces := workplaceview.Workspaces{Store: r.store}
	own := r.store.SessionProjectName(session)
	return r.facts.MentionFacts(reader, mentions, func(ctx context.Context, place string) (string, bool) {
		target, ok := worktree.TargetAt(workspaces.Projects(), own, place)
		if !ok {
			return "", false
		}
		repoDir, err := worktree.LocateRepository(ctx, workspaces, target)
		return repoDir, err == nil
	})
}

func asAuthor(ctx context.Context, inbound gateway.Inbound) (context.Context, bool) {
	gatewayKind := inbound.Conversation.Gateway
	if gatewayKind == "" || inbound.AuthorID == authz.LocalPersonID {
		return ctx, true
	}
	if inbound.AuthorID == "" {
		return ctx, false
	}
	return authz.WithPrincipal(ctx, authz.Principal{ID: gatewayKind + ":" + inbound.AuthorID}), true
}
