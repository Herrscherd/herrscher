package issuetrigger

import (
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errClaimStuck = localized.NewSentinel(clitext.IssueTriggerClaimStuck, "issue trigger could not release a claim")

// ReleaseOrphans releases the claims whose session never opened, so that the next read takes their issues again.
func (p *Poller) ReleaseOrphans() error {
	for _, claim := range p.store.IssueClaims() {
		if p.store.SessionNamed(claim.Session) {
			continue
		}
		if err := p.store.ReleaseIssue(claim.Repo, claim.Number); err != nil {
			return fmt.Errorf("%w %s #%d: %w", errClaimStuck, claim.Repo, claim.Number, err)
		}
		p.log.Info("issue trigger: released a claim whose session never opened", "repo", claim.Repo, "number", claim.Number)
	}
	return nil
}
