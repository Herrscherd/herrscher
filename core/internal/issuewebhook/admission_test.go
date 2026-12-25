package issuewebhook

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
)

const (
	servedRepo = "https://forge.example.test/Herrscherd/herrscher"
	otherRepo  = "https://forge.example.test/Herrscherd/other"
)

type fakeTrigger struct {
	served  contracts.ForgeRepoRef
	refusal error
	hold    chan struct{}
	offered atomic.Int32
	opened  atomic.Int32
}

func servingTrigger(t *testing.T) *fakeTrigger {
	t.Helper()
	return &fakeTrigger{served: parsedRepo(t, servedRepo)}
}

func (f *fakeTrigger) Serves(repo contracts.ForgeRepoRef) bool { return f.served.SameRepo(repo) }

func (f *fakeTrigger) Offer(contracts.ForgeRepoRef, contracts.Issue, []string) (func(context.Context) error, error) {
	if f.hold != nil {
		<-f.hold
	}
	f.offered.Add(1)
	if f.refusal != nil {
		return nil, f.refusal
	}
	return func(context.Context) error {
		f.opened.Add(1)
		return nil
	}, nil
}

func parsedRepo(t *testing.T, repo string) contracts.ForgeRepoRef {
	t.Helper()
	parsed, err := contracts.ParseRepoRef(repo)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func announcedOn(t *testing.T, repo string) Event {
	t.Helper()
	parsed := parsedRepo(t, repo)
	ref, err := contracts.NewIssueRef(parsed, 7)
	if err != nil {
		t.Fatal(err)
	}
	return Event{Repo: parsed, Issue: contracts.Issue{Ref: ref}, Texts: []string{"body"}}
}

func admissionTo(trigger Trigger) *admission {
	return newAdmission(trigger, slog.New(slog.DiscardHandler))
}

func TestOnlyTheRepositoriesOfTheTriggerAreOffered(t *testing.T) {
	trigger := servingTrigger(t)
	admitted := admissionTo(trigger)
	if err := admitted.admit(t.Context(), announcedOn(t, otherRepo)); err != nil {
		t.Fatalf("a repository without a trigger must be ignored, got %v", err)
	}
	if err := admitted.admit(t.Context(), announcedOn(t, "https://forge.example.test/herrscherd/HERRSCHER")); err != nil {
		t.Fatal(err)
	}
	admitted.close()
	if trigger.offered.Load() != 1 || trigger.opened.Load() != 1 {
		t.Fatalf("offered = %d, opened = %d, want the served repository alone", trigger.offered.Load(), trigger.opened.Load())
	}
}

func TestARefusedOfferOpensNoSession(t *testing.T) {
	for _, refusal := range []error{issuetrigger.ErrNotOffered, errors.New("disk full")} {
		trigger := servingTrigger(t)
		trigger.refusal = refusal
		admitted := admissionTo(trigger)
		if err := admitted.admit(t.Context(), announcedOn(t, servedRepo)); err != nil {
			t.Fatal(err)
		}
		admitted.close()
		if trigger.offered.Load() != 1 || trigger.opened.Load() != 0 {
			t.Fatalf("%v: offered = %d, opened = %d, want one offer and no session", refusal, trigger.offered.Load(), trigger.opened.Load())
		}
	}
}

func TestAClosedAdmissionRefusesTheIssueOfAServedRepository(t *testing.T) {
	trigger := servingTrigger(t)
	admitted := admissionTo(trigger)
	admitted.close()
	if err := admitted.admit(t.Context(), announcedOn(t, servedRepo)); !errors.Is(err, errUnavailable) {
		t.Fatalf("admit after close = %v, want errUnavailable so that the forge delivers again", err)
	}
	if err := admitted.admit(t.Context(), announcedOn(t, otherRepo)); err != nil {
		t.Fatalf("admit after close for a repository without a trigger = %v, want it ignored", err)
	}
	if trigger.offered.Load() != 0 {
		t.Fatalf("offered = %d after close, want none", trigger.offered.Load())
	}
}

func TestAnOfferWaitingForAReadDoesNotDelayTheAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		trigger := servingTrigger(t)
		trigger.hold = make(chan struct{})
		admitted := admissionTo(trigger)
		if err := admitted.admit(t.Context(), announcedOn(t, servedRepo)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if trigger.offered.Load() != 0 {
			t.Fatal("control failed: the offer did not wait")
		}
		close(trigger.hold)
		admitted.close()
		if trigger.opened.Load() != 1 {
			t.Fatal("close returned before the session of the admitted issue was opened")
		}
	})
}

func TestACloseRacingTheDeliveriesLeavesNoClaimWithoutItsSession(t *testing.T) {
	event := announcedOn(t, servedRepo)
	for range 200 {
		trigger := servingTrigger(t)
		admitted := admissionTo(trigger)
		var deliveries sync.WaitGroup
		for range 16 {
			deliveries.Go(func() {
				if err := admitted.admit(t.Context(), event); err != nil && !errors.Is(err, errUnavailable) {
					t.Error(err)
				}
			})
		}
		admitted.close()
		deliveries.Wait()
		if trigger.offered.Load() != trigger.opened.Load() {
			t.Fatalf("offered = %d, opened = %d: a claim was left without its session", trigger.offered.Load(), trigger.opened.Load())
		}
	}
}

func serverNeeds(t *testing.T) Needs {
	t.Helper()
	cfg, err := ParseConfig("127.0.0.1:0", testSecret)
	if err != nil {
		t.Fatal(err)
	}
	return Needs{
		Messages: clitext.NewMessages(),
		Config:   cfg,
		Declared: testWebhook(),
		Trigger:  servingTrigger(t),
		Now:      testNow,
		Log:      slog.New(slog.DiscardHandler),
	}
}

func TestTheServerReadsABodyWithinTenSeconds(t *testing.T) {
	needs := serverNeeds(t)
	served, err := newHTTPServer(t.Context(), needs, admissionTo(needs.Trigger))
	if err != nil {
		t.Fatal(err)
	}
	if served.ReadTimeout <= 0 || served.ReadTimeout > 10*time.Second {
		t.Fatalf("ReadTimeout = %v, want within 10s", served.ReadTimeout)
	}
}

func TestTheServerStopsQuietlyWithItsContext(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	server, err := Listen(ctx, serverNeeds(t))
	if err != nil {
		t.Fatal(err)
	}
	stop()
	if err := server.Serve(ctx); err != nil {
		t.Fatalf("Serve = %v, want no error when the context ends", err)
	}
	server.Drain()
}

func TestAServerThatGoesDownAloneReportsItsStop(t *testing.T) {
	server, err := Listen(t.Context(), serverNeeds(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := server.listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err := server.Serve(t.Context()); !errors.Is(err, ErrStopped) {
		t.Fatalf("Serve = %v, want ErrStopped", err)
	}
	server.Drain()
}

func TestAWebhookNoForgeDeclaresIsRefused(t *testing.T) {
	needs := serverNeeds(t)
	needs.Declared = nil
	if _, err := Listen(t.Context(), needs); !errors.Is(err, ErrUndeclared) {
		t.Fatalf("Listen = %v, want ErrUndeclared", err)
	}
}
