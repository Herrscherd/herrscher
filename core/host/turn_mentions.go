package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type mentionFacts interface {
	MentionFacts(ctx context.Context, dir string, numbers []int) []contracts.TurnMention
}

func (t *sessionTable) mentionsOf(session string) func(context.Context, contracts.Inbound) []contracts.TurnMention {
	return func(ctx context.Context, inbound contracts.Inbound) []contracts.TurnMention {
		return t.readMentions(ctx, session, inbound)
	}
}

func (t *sessionTable) readMentions(ctx context.Context, session string, inbound contracts.Inbound) []contracts.TurnMention {
	numbers := sessionforge.MentionNumbers(inbound.Text)
	if len(numbers) == 0 || t.mentionReads == nil || t.store == nil {
		return nil
	}
	if gateway := inbound.Conversation.Gateway; gateway != "" && inbound.AuthorID != "" {
		ctx = authz.WithPrincipal(ctx, authz.Principal{ID: gateway + ":" + inbound.AuthorID})
	}
	dir, err := worktree.LocateRepository(ctx, recordedWorkspaces{store: t.store}, worktree.Target{Project: t.store.SessionProjectName(session)})
	if err != nil {
		return nil
	}
	return t.mentionReads.MentionFacts(ctx, dir, numbers)
}
