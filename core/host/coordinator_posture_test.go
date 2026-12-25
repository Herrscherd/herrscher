package host

import (
	"context"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func newPostureCoordinator(events *[]string, closer *fakeCloser, posture func(string, string) error) *coordinator {
	km := map[string]bool{"scripter": true}
	seed := func(sess, _ string, _ backlog.Handoff) bool {
		*events = append(*events, "seed:"+sess)
		return true
	}
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{}, fakeAgents{known: km}, &fakeWTC{clean: true}, fakeSessions{list: []state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}}, closer, seed)
	c.posture = func(_ context.Context, session, mode string) error {
		*events = append(*events, "posture:"+session+":"+mode)
		return posture(session, mode)
	}
	return c
}

func TestDelegateWithPostureSetsPostureBeforeSeed(t *testing.T) {
	var events []string
	c := newPostureCoordinator(&events, &fakeCloser{}, func(string, string) error { return nil })

	worker, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "plan")
	if err != nil {
		t.Fatalf("delegate with posture: %v", err)
	}
	want := []string{"posture:" + worker + ":plan", "seed:" + worker}
	if !slices.Equal(events, want) {
		t.Fatalf("posture must land before the seed: got %v, want %v", events, want)
	}
}

func TestDelegateWithoutPostureLeavesPostureAlone(t *testing.T) {
	var events []string
	c := newPostureCoordinator(&events, &fakeCloser{}, func(string, string) error { return nil })

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if !slices.Equal(events, []string{"seed:lead-scripter"}) {
		t.Fatalf("a plain delegation must not touch the posture: %v", events)
	}
}

func TestDelegateWithPostureRefusedClosesWorkerAndSeedsNothing(t *testing.T) {
	var events []string
	closer := &fakeCloser{}
	refusal := errors.New("plan cannot be enforced")
	c := newPostureCoordinator(&events, closer, func(string, string) error { return refusal })

	_, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "plan")
	if !errors.Is(err, refusal) {
		t.Fatalf("the posture refusal must reach the caller, got %v", err)
	}
	if !slices.Contains(closer.closed, "lead-scripter") {
		t.Fatalf("the worker must be closed when its posture is refused: closed %v", closer.closed)
	}
	if slices.Contains(events, "seed:lead-scripter") {
		t.Fatalf("nothing may be seeded when the posture is refused: %v", events)
	}
}
