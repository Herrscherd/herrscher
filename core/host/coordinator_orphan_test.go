package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errCloseRefused = errors.New("le retrait de la session a été refusé")

func cancelledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func orphanCoordinator(closer *fakeCloser, agents fakeAgents, sessions []state.Session) *coordinator {
	seed := func(string, string, handoffSender) bool { return false }
	return newCoordinator(clitext.NewMessages(), &fakeCreator{}, agents, &fakeWTC{clean: true}, fakeSessions{list: sessions}, closer, seed)
}

func assertOrphanedSession(t *testing.T, err error, session string) {
	t.Helper()
	orphan, found := errors.AsType[*orphanedSessionError](err)
	if !found {
		t.Fatalf("error %v does not report the orphaned session", err)
	}
	if orphan.Session != session {
		t.Fatalf("orphaned session = %q, want %q", orphan.Session, session)
	}
	if !errors.Is(err, errCloseRefused) {
		t.Fatalf("rollback cause not reachable through errors.Is: %v", err)
	}
	if !errors.Is(err, errSeedTimedOut) {
		t.Fatalf("seed cause not reachable through errors.Is: %v", err)
	}
	owner := clitext.NewMessages()
	english := localizeHostError(owner, clitext.NewMessages(), i18n.English, err).Error()
	if !strings.Contains(english, `session "`+session+`" is still running`) || !strings.Contains(english, "herrscher session close "+session) {
		t.Fatalf("English error does not name the orphan and the command to close it: %q", english)
	}
	french := localizeHostError(owner, clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(french, `la session "`+session+`" reste en marche`) || !strings.Contains(french, "herrscher session close "+session) {
		t.Fatalf("French error does not name the orphan and the command to close it: %q", french)
	}
}

func TestHandoffReportsOrphanWhenRollbackFails(t *testing.T) {
	closer := &fakeCloser{err: errCloseRefused}
	c := orphanCoordinator(closer, fakeAgents{known: map[string]bool{"scripter": true}},
		[]state.Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha"}})

	name, err := c.Handoff(cancelledContext(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "finir le module",
	})
	if err == nil {
		t.Fatal("a handoff whose rollback failed must fail")
	}
	if name != "" {
		t.Fatalf("handoff returned %q next to its error", name)
	}
	if len(closer.closed) != 1 || closer.closed[0] != "alpha-scripter" {
		t.Fatalf("expected rollback close of alpha-scripter, got %v", closer.closed)
	}
	assertOrphanedSession(t, err, "alpha-scripter")
}

func TestDelegateReportsOrphanWhenRollbackFails(t *testing.T) {
	closer := &fakeCloser{err: errCloseRefused}
	c := orphanCoordinator(closer, fakeAgents{known: map[string]bool{"scripter": true}},
		[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}})

	worker, err := c.Delegate(cancelledContext(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "écris le module",
	})
	if err == nil {
		t.Fatal("a delegation whose rollback failed must fail")
	}
	if worker != "" {
		t.Fatalf("delegate returned %q next to its error", worker)
	}
	assertOrphanedSession(t, err, "lead-scripter")
}

func TestDelegateAsRoleReportsOrphanWhenRollbackFails(t *testing.T) {
	closer := &fakeCloser{err: errCloseRefused}
	target := agent.Agent{Name: "scripter", Backend: "cedar", WorkerModels: map[string]string{"research": "gum-mini"}}
	c := orphanCoordinator(closer, fakeAgents{profiles: map[string]agent.Agent{target.Name: target}},
		[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan"}})

	worker, err := c.Delegate(cancelledContext(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err == nil {
		t.Fatal("a role delegation whose rollback failed must fail")
	}
	if worker != "" {
		t.Fatalf("delegate returned %q next to its error", worker)
	}
	assertOrphanedSession(t, err, "lead-scripter")
}

func TestRouteReportsOrphanWhenRollbackFails(t *testing.T) {
	closer := &fakeCloser{err: errCloseRefused}
	roster := []agent.Agent{{Name: "netter", Tags: []string{"network"}}}
	c := orphanCoordinator(closer, fakeAgents{roster: roster},
		[]state.Session{{Name: "lead", Project: "p", Worktree: "/wt/lead"}})

	chosen, session, err := c.Route(cancelledContext(), contracts.RouteRequest{
		FromSession: "lead", Task: "un module network",
	})
	if err == nil {
		t.Fatal("a route whose rollback failed must fail")
	}
	if chosen != "" || session != "" {
		t.Fatalf("route returned %q/%q next to its error", chosen, session)
	}
	assertOrphanedSession(t, err, "lead-netter")
}

func TestRouteAsRoleReportsOrphanWhenRollbackFails(t *testing.T) {
	closer := &fakeCloser{err: errCloseRefused}
	roster := []agent.Agent{{Name: "netter", Tags: []string{"network"}, Backend: "cedar", WorkerModels: map[string]string{"research": "gum-mini"}}}
	c := orphanCoordinator(closer, fakeAgents{roster: roster},
		[]state.Session{{Name: "lead", Project: "p", Worktree: "/wt/lead", Vendor: "banyan"}})

	chosen, session, err := c.Route(cancelledContext(), contracts.RouteRequest{
		FromSession: "lead", Task: "un module network", Role: "research",
	})
	if err == nil {
		t.Fatal("a role route whose rollback failed must fail")
	}
	if chosen != "" || session != "" {
		t.Fatalf("route returned %q/%q next to its error", chosen, session)
	}
	assertOrphanedSession(t, err, "lead-netter")
}

func TestFanOutRollbackFailureDoesNotSealTheCohort(t *testing.T) {
	closer := &fakeCloser{err: errCloseRefused}
	c := orphanCoordinator(closer, fakeAgents{known: map[string]bool{"scripter": true}},
		[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}})

	spawned, err := c.FanOut(cancelledContext(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter", Tasks: []string{"a", "b"},
	})
	if err == nil {
		t.Fatal("a fan-out whose rollback failed must fail")
	}
	if len(spawned) != 0 {
		t.Fatalf("fan-out reported %v as delivered workers", spawned)
	}
	if _, sealed := c.expected["lead"]; sealed {
		t.Fatalf("the cohort was sealed to %d although no worker was spawned", c.expected["lead"])
	}
	assertOrphanedSession(t, err, "lead-scripter")
}

func TestRollbackThatSucceedsReportsOnlyTheSeedTimeout(t *testing.T) {
	closer := &fakeCloser{}
	c := orphanCoordinator(closer, fakeAgents{known: map[string]bool{"scripter": true}},
		[]state.Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha"}})

	name, err := c.Handoff(cancelledContext(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "finir le module",
	})
	if err == nil {
		t.Fatal("a handoff whose seed timed out must fail")
	}
	if name != "" {
		t.Fatalf("handoff returned %q next to its error", name)
	}
	if _, found := errors.AsType[*orphanedSessionError](err); found {
		t.Fatalf("a rolled back session was reported as orphaned: %v", err)
	}
	if !errors.Is(err, errSeedTimedOut) {
		t.Fatalf("seed timeout not reachable through errors.Is: %v", err)
	}
	const frenchSeedTimeout = `la session "alpha-scripter" a été créée, le semis a expiré : retour en arrière effectué`
	messages := clitext.NewMessages()
	seedText := (&seedTimedOutError{messages: messages, Session: "alpha-scripter"}).Phrase(messages, i18n.French)
	if seedText != frenchSeedTimeout {
		t.Fatalf("seed timeout rendered %q in French, want %q", seedText, frenchSeedTimeout)
	}
	french := localizeHostError(messages, clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(french, frenchSeedTimeout) {
		t.Fatalf("a rolled back session was not announced in French: %q", french)
	}
	if strings.Contains(french, "reste en marche") {
		t.Fatalf("a rolled back session was announced as still running: %q", french)
	}
}
