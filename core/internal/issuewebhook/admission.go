package issuewebhook

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
)

// Trigger opens the session of an announced issue. Offer refuses with issuetrigger.ErrNotOffered
// the issue it does not select, and claims the one it does until the returned opening has run.
type Trigger interface {
	Serves(repo contracts.ForgeRepoRef) bool
	Offer(repo contracts.ForgeRepoRef, issue contracts.Issue, texts []string) (func(context.Context) error, error)
}

type admission struct {
	trigger Trigger
	log     *slog.Logger

	mu       sync.RWMutex
	closed   bool
	openings sync.WaitGroup
}

func newAdmission(trigger Trigger, log *slog.Logger) *admission {
	return &admission{trigger: trigger, log: log}
}

func (a *admission) admit(ctx context.Context, event Event) error {
	if !a.trigger.Serves(event.Repo) {
		return nil
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.closed {
		return errUnavailable
	}
	a.openings.Go(func() { a.open(ctx, event) })
	return nil
}

func (a *admission) open(ctx context.Context, event Event) {
	repo, number := event.Repo.String(), event.Issue.Ref.Number()
	openSession, err := a.trigger.Offer(event.Repo, event.Issue, event.Texts)
	if errors.Is(err, issuetrigger.ErrNotOffered) {
		return
	}
	if err != nil {
		a.log.Warn("issue webhook: offer failed, the next read retries the issue", "repo", repo, "number", number, "err", err)
		return
	}
	if err := openSession(ctx); err != nil {
		a.log.Error("issue webhook: session not opened", "repo", repo, "number", number, "err", err)
	}
}

func (a *admission) close() {
	a.mu.Lock()
	a.closed = true
	a.mu.Unlock()
	a.openings.Wait()
}
