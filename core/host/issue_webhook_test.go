package host

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
)

type fakeOffer struct {
	mu    sync.Mutex
	repos []string
}

func (f *fakeOffer) Offer(_ context.Context, target issuetrigger.Target, _ contracts.Issue, _ []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.repos = append(f.repos, target.Repo.String())
	return nil
}

func webhookEvent(t *testing.T, repo string) issuewebhook.Event {
	t.Helper()
	ref, err := contracts.ParseRepoRef(repo)
	if err != nil {
		t.Fatal(err)
	}
	issue, err := contracts.NewIssueRef(ref, 7)
	if err != nil {
		t.Fatal(err)
	}
	return issuewebhook.Event{Repo: ref, Issue: contracts.Issue{Ref: issue}, Texts: []string{"body"}}
}

func TestWebhookRoutesIgnoreRepositoriesNotInIssueTriggers(t *testing.T) {
	targets, err := issueTriggerTargets(map[string]config.IssueTriggerConfig{
		"github.com/Herrscherd/herrscher": {Labels: []string{"ready"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	offer := &fakeOffer{}
	routes := issueWebhookRoutes{poller: offer, targets: targets}

	if err := routes.Dispatch(context.Background(), webhookEvent(t, "https://github.com/Herrscherd/other")); err != nil {
		t.Fatal(err)
	}
	if len(offer.repos) != 0 {
		t.Fatalf("an unlisted repository reached the poller: %v", offer.repos)
	}

	if err := routes.Dispatch(context.Background(), webhookEvent(t, "https://github.com/herrscherd/HERRSCHER")); err != nil {
		t.Fatal(err)
	}
	if len(offer.repos) != 1 || offer.repos[0] != "github.com/Herrscherd/herrscher" {
		t.Fatalf("listed repository offers = %v", offer.repos)
	}
}

func TestWebhookIsOffByDefault(t *testing.T) {
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "")
	t.Setenv("HERRSCHER_WEBHOOK_SECRET", "")
	cfg, err := issueWebhookSettings(newHostMessages())
	if err != nil || cfg.Enabled() {
		t.Fatalf("settings = enabled %v, err %v; want disabled", cfg.Enabled(), err)
	}
}

func TestWebhookStartupRefusesAnAddressWithoutSecret(t *testing.T) {
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "127.0.0.1:8787")
	t.Setenv("HERRSCHER_WEBHOOK_SECRET", "")
	_, err := issueWebhookSettings(newHostMessages())
	if !errors.Is(err, issuewebhook.ErrSecretMissing) {
		t.Fatalf("error = %v, want ErrSecretMissing", err)
	}
}

func TestWebhookSecretIsRemovedFromTheEnvironment(t *testing.T) {
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "127.0.0.1:8787")
	t.Setenv("HERRSCHER_WEBHOOK_SECRET", "0123456789abcdef-test")
	cfg, err := issueWebhookSettings(newHostMessages())
	if err != nil || !cfg.Enabled() {
		t.Fatalf("settings = enabled %v, err %v; want enabled", cfg.Enabled(), err)
	}
	if _, set := os.LookupEnv("HERRSCHER_WEBHOOK_SECRET"); set {
		t.Fatal("the secret stays in the environment that child processes inherit")
	}
}
