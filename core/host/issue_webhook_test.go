package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakeOffer struct {
	mu    sync.Mutex
	repos []string
	ran   atomic.Int32
}

func (f *fakeOffer) Offer(target issuetrigger.Target, _ contracts.Issue, _ []string) (func(context.Context) error, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.repos = append(f.repos, target.Repo.String())
	return func(context.Context) error {
		f.ran.Add(1)
		return nil
	}, nil
}

func newRoutes(targets []issuetrigger.Target, offer issueOffer) issueWebhookRoutes {
	return issueWebhookRoutes{poller: offer, targets: targets, opening: &webhookOpenings{}, log: discardLogger()}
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
		"forge.example.test/Herrscherd/herrscher": {Labels: []string{"ready"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	offer := &fakeOffer{}
	routes := newRoutes(targets, offer)

	if err := routes.dispatch(context.Background(), webhookEvent(t, "https://forge.example.test/Herrscherd/other")); err != nil {
		t.Fatal(err)
	}
	if err := routes.dispatch(context.Background(), webhookEvent(t, "https://forge.example.test/herrscherd/HERRSCHER")); err != nil {
		t.Fatal(err)
	}
	routes.opening.close()
	if len(offer.repos) != 1 || offer.repos[0] != "forge.example.test/Herrscherd/herrscher" {
		t.Fatalf("listed repository offers = %v", offer.repos)
	}
}

func TestWebhookRunsTheOpeningOfAListedRepositoryAndWaitsForIt(t *testing.T) {
	targets, err := issueTriggerTargets(map[string]config.IssueTriggerConfig{
		"forge.example.test/Herrscherd/herrscher": {Labels: []string{"ready"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	offer := &fakeOffer{}
	routes := newRoutes(targets, offer)
	if err := routes.dispatch(context.Background(), webhookEvent(t, "https://forge.example.test/Herrscherd/herrscher")); err != nil {
		t.Fatal(err)
	}
	routes.opening.close()
	if offer.ran.Load() != 1 {
		t.Fatalf("openings run = %d, want 1", offer.ran.Load())
	}
}

func TestWebhookDispatchAfterCloseLaunchesNothing(t *testing.T) {
	targets, err := issueTriggerTargets(map[string]config.IssueTriggerConfig{
		"forge.example.test/Herrscherd/herrscher": {Labels: []string{"ready"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	offer := &fakeOffer{}
	routes := newRoutes(targets, offer)
	routes.opening.close()

	err = routes.dispatch(context.Background(), webhookEvent(t, "https://forge.example.test/Herrscherd/herrscher"))
	if !errors.Is(err, issuewebhook.ErrUnavailable) {
		t.Fatalf("dispatch error = %v, want ErrUnavailable", err)
	}
	if len(offer.repos) != 0 || offer.ran.Load() != 0 {
		t.Fatalf("a dispatch after close reached the poller (%v) or ran an opening (%d)", offer.repos, offer.ran.Load())
	}
}

func TestWebhookServerReadsBodiesWithinTenSeconds(t *testing.T) {
	cfg, err := issuewebhook.ParseConfig("127.0.0.1:8787", testWebhookSecret)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := newWebhookServer(context.Background(), cfg, testIssueWebhook(), newRoutes(nil, &fakeOffer{}).bind(context.Background()), discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	if srv.ReadTimeout <= 0 || srv.ReadTimeout > 10*time.Second {
		t.Fatalf("ReadTimeout = %v, want within 10s", srv.ReadTimeout)
	}
}

func TestWebhookConfigIsValidatedBeforeTheStateAndThePluginsStart(t *testing.T) {
	resetWebhookCapture(t)
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "127.0.0.1:8787")
	t.Setenv("HERRSCHER_WEBHOOK_SECRET", "")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(statePath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	var warnings bytes.Buffer
	options := Options{
		Runtime:          testRuntime(t),
		StatePath:        statePath,
		RemoteCategories: categorySet(contracts.CategoryGateway),
		Warnings:         &warnings,
	}
	err := serveHub(context.Background(), clitext.NewMessages(), nil, nil, options, time.Now, time.Second)
	if !errors.Is(err, issuewebhook.ErrSecretMissing) {
		t.Fatalf("error = %v, want ErrSecretMissing before the state is loaded", err)
	}
	if warnings.Len() != 0 {
		t.Fatalf("a remote plugin category was processed before the refusal: %q", warnings.String())
	}
}

func TestRemoteCategoryWarningReachesTheWarningsWriter(t *testing.T) {
	var warnings bytes.Buffer
	startRemotePluginHosts(context.Background(), "unused", categorySet(contracts.CategoryGateway), operatorLogger(&warnings))
	if !strings.Contains(warnings.String(), "remote category not yet supported") {
		t.Fatalf("control failed: the warning did not reach the writer: %q", warnings.String())
	}
}

func TestCloseRacingDispatchLeavesNoOrphanClaim(t *testing.T) {
	targets, err := issueTriggerTargets(map[string]config.IssueTriggerConfig{
		"forge.example.test/Herrscherd/herrscher": {Labels: []string{"ready"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	event := webhookEvent(t, "https://forge.example.test/Herrscherd/herrscher")
	for range 200 {
		offer := &fakeOffer{}
		routes := newRoutes(targets, offer)
		var dispatchers sync.WaitGroup
		for range 16 {
			dispatchers.Go(func() {
				if err := routes.dispatch(context.Background(), event); err != nil && !errors.Is(err, issuewebhook.ErrUnavailable) {
					t.Error(err)
				}
			})
		}
		routes.opening.close()
		dispatchers.Wait()
		offer.mu.Lock()
		claims := len(offer.repos)
		offer.mu.Unlock()
		if int32(claims) != offer.ran.Load() {
			t.Fatalf("claims = %d, sessions opened = %d; a claim was left without its opening", claims, offer.ran.Load())
		}
	}
}

func TestStartupReleasesClaimsWhoseSessionNeverOpened(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if _, err := store.ClaimIssue("forge.example.test/Herrscherd/herrscher", 1, "issue-lost-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ClaimIssue("forge.example.test/Herrscherd/herrscher", 2, "issue-kept-2"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "issue-kept-2"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := releaseOrphanClaims(store, discardLogger()); err != nil {
		t.Fatal(err)
	}
	if claimed, err := store.ClaimIssue("forge.example.test/Herrscherd/herrscher", 1, "issue-lost-1"); err != nil || !claimed {
		t.Fatalf("claimed = %v, err = %v; the orphan claim must be released", claimed, err)
	}
	if claimed, err := store.ClaimIssue("forge.example.test/Herrscherd/herrscher", 2, "issue-kept-2"); err != nil || claimed {
		t.Fatalf("claimed = %v, err = %v; a claim with a live session must stay", claimed, err)
	}
}

func TestWebhookIsOffByDefault(t *testing.T) {
	resetWebhookCapture(t)
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "")
	t.Setenv("HERRSCHER_WEBHOOK_SECRET", "")
	cfg, err := issueWebhookSettings(clitext.NewMessages())
	if err != nil || cfg.Enabled() {
		t.Fatalf("settings = enabled %v, err %v; want disabled", cfg.Enabled(), err)
	}
}

func TestWebhookStartupRefusesAnAddressWithoutSecret(t *testing.T) {
	resetWebhookCapture(t)
	t.Setenv("HERRSCHER_WEBHOOK_ADDR", "127.0.0.1:8787")
	t.Setenv("HERRSCHER_WEBHOOK_SECRET", "")
	_, err := issueWebhookSettings(clitext.NewMessages())
	if !errors.Is(err, issuewebhook.ErrSecretMissing) {
		t.Fatalf("error = %v, want ErrSecretMissing", err)
	}
}
