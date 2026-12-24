package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

func (p sessionPRs) originTarget(ctx context.Context, language i18n.Language, dir string, effect contracts.Effect) (issueTarget, error) {
	repo, err := prOriginRepo(ctx, dir)
	if err != nil {
		return issueTarget{}, p.failure(language, err)
	}
	credentials, err := p.grant(ctx, language, repo, effect)
	if err != nil {
		return issueTarget{}, err
	}
	client, err := p.opener(ctx, repo.Host(), credentials)
	if err != nil {
		return issueTarget{}, p.failure(language, err)
	}
	return issueTarget{language: language, forge: client, repo: repo}, nil
}

func (p sessionPRs) projectTarget(ctx context.Context, lang languageSource, project, repo string) (issueTarget, error) {
	language := clitext.CallerLanguage(ctx, lang)
	dir, err := worktree.LocateRepository(ctx, recordedWorkspaces{store: p.store}, worktree.Target{Project: project, Repository: repo})
	if err != nil {
		return issueTarget{}, worktreecmd.Explain(p.messages, language, err)
	}
	return p.originTarget(ctx, language, dir, contracts.EffectRead)
}
