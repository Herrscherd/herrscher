package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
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
	if err := repoOfProject(p.store, project, repo); err != nil {
		return issueTarget{}, err
	}
	dir, refusal := worktreeBranchesDir(ctx, p.store, project, repo)
	if refusal.key != "" {
		return issueTarget{}, p.messages.Failure(language, worktreeBranchesError{key: refusal.key}, refusal.key, clitext.Params{clitext.ParamName: escapeLine(refusal.name)})
	}
	return p.originTarget(ctx, language, dir, contracts.EffectRead)
}
