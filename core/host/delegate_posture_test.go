package host

import (
	"context"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func newCappedPostureCoordinator(t *testing.T, leadApprovals, daemonMode string, creator *fakeCreator, events *[]string) *coordinator {
	t.Helper()
	seed := func(sess, _ string, _ handoffSender) bool {
		*events = append(*events, "seed:"+sess)
		return true
	}
	sessions := fakeSessions{list: []state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead", Approvals: leadApprovals}}}
	c := newCoordinator(newHostMessages(), creator, fakeAgents{known: map[string]bool{"scripter": true}}, &fakeWTC{clean: true}, sessions, &fakeCloser{}, seed)
	c.posture = func(_ context.Context, session, mode string) error {
		*events = append(*events, "posture:"+session+":"+mode)
		return nil
	}
	c.daemonMode = func() string { return daemonMode }
	return c
}

func TestDelegateRefusesAModeMorePermissiveThanTheCallerBeforeCreating(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newCappedPostureCoordinator(t, "plan", "bypass", creator, &events)

	_, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "bypass")
	if !errors.Is(err, errDelegatePostureEscalation) {
		t.Fatalf("a worker must not outrank its caller: got %v", err)
	}
	if creator.spec.Name != "" {
		t.Fatalf("the refused worker must not be created: %+v", creator.spec)
	}
	if len(events) != 0 {
		t.Fatalf("nothing may be posted or seeded on a refusal: %v", events)
	}
}

func TestDelegateRefusesAModeAboveTheDaemonDefaultWhenTheCallerHasNoMode(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newCappedPostureCoordinator(t, "", "plan", creator, &events)

	_, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "auto")
	if !errors.Is(err, errDelegatePostureEscalation) {
		t.Fatalf("a caller on the daemon default must not hand out a more permissive mode: got %v", err)
	}
	if creator.spec.Name != "" {
		t.Fatalf("the refused worker must not be created: %+v", creator.spec)
	}
}

func TestDelegateAcceptsAModeAsStrictAsTheCaller(t *testing.T) {
	var events []string
	c := newCappedPostureCoordinator(t, "plan", "bypass", &fakeCreator{}, &events)

	worker, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "plan")
	if err != nil {
		t.Fatalf("a mode as strict as the caller's must be accepted: %v", err)
	}
	if want := []string{"posture:" + worker + ":plan", "seed:" + worker}; !slices.Equal(events, want) {
		t.Fatalf("events: got %v, want %v", events, want)
	}
}

func TestDelegateAcceptsAStricterModeThanTheCaller(t *testing.T) {
	var events []string
	c := newCappedPostureCoordinator(t, "bypass", "bypass", &fakeCreator{}, &events)

	worker, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "plan")
	if err != nil {
		t.Fatalf("a stricter mode must be accepted: %v", err)
	}
	if !slices.Contains(events, "posture:"+worker+":plan") {
		t.Fatalf("the stricter mode must be applied: %v", events)
	}
}

func TestDelegateWithoutModeInheritsTheCallerWhenStricterThanTheDefault(t *testing.T) {
	var events []string
	c := newCappedPostureCoordinator(t, "plan", "bypass", &fakeCreator{}, &events)

	worker, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	})
	if err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if want := []string{"posture:" + worker + ":plan", "seed:" + worker}; !slices.Equal(events, want) {
		t.Fatalf("a worker must not outrank its caller by default: got %v, want %v", events, want)
	}
}

func TestDelegateWithoutModeKeepsTheDefaultWhenTheCallerIsAsPermissive(t *testing.T) {
	var events []string
	c := newCappedPostureCoordinator(t, "bypass", "plan", &fakeCreator{}, &events)

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if !slices.Equal(events, []string{"seed:lead-scripter"}) {
		t.Fatalf("a caller above the default must leave the worker on the default: %v", events)
	}
}

func TestRedelegationCannotEscalateThroughAWorker(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newCappedPostureCoordinator(t, "plan", "bypass", creator, &events)

	worker, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "plan")
	if err != nil {
		t.Fatalf("first delegation: %v", err)
	}
	c.sessions = fakeSessions{list: []state.Session{{Name: worker, Project: "proj", Worktree: "/wt/worker", Approvals: "plan"}}}
	creator.spec = contracts.CreateSession{}

	_, err = c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: worker, ToAgent: "scripter", Task: "relance",
	}, "bypass")
	if !errors.Is(err, errDelegatePostureEscalation) {
		t.Fatalf("a plan worker must not delegate a bypass worker: got %v", err)
	}
	if creator.spec.Name != "" {
		t.Fatalf("the escalated worker must not be created: %+v", creator.spec)
	}
}

func TestDelegateRejectsAnUnknownModeBeforeCreating(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newCappedPostureCoordinator(t, "bypass", "bypass", creator, &events)

	if _, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "yolo"); err == nil {
		t.Fatal("an unknown mode must be refused")
	}
	if creator.spec.Name != "" || len(events) != 0 {
		t.Fatalf("an unknown mode must create nothing: spec %+v events %v", creator.spec, events)
	}
}
