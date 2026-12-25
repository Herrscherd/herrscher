package fleet

import (
	"context"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

// EnsureRepository makes sure the host called name has project at repo, and clones it from the origin of the local copy when it does not.
func (p *Placement) EnsureRepository(ctx context.Context, name, project, repo string) error {
	host, transport, err := p.Reach(name)
	if err != nil {
		return err
	}
	if refusal := host.CheckProject(project); refusal != nil {
		return refusal
	}
	if project == "" {
		return nil
	}
	if _, missing := capture(ctx, transport, "test", "-d", repo+"/.git"); missing == nil {
		return nil
	}
	origin, err := p.cloneOrigin(ctx, repo)
	if err != nil {
		return clitext.NewMessages().CausedFailure(i18n.English, err, clitext.HostsClone, clitext.Params{clitext.ParamProject: project, clitext.ParamHost: name})
	}
	_, err = capture(ctx, transport, "git", "clone", "--", origin, repo)
	return err
}

func (p *Placement) cloneOrigin(ctx context.Context, repo string) (string, error) {
	origin, err := gitenv.Origin(ctx, p.needs.LocalCopy(repo))
	if err != nil {
		return "", err
	}
	return origin, gitenv.RefuseCloneOrigin(origin)
}
