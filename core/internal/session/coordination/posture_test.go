package coordination

import (
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestDelegateRecordingRunsTheHookBeforeTheTaskIsSent(t *testing.T) {
	var events []string
	c := newPostureCoordinator(&events, &fakeCloser{}, func(string, string) error { return nil })

	worker, err := c.DelegateRecording(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "relis la demande",
	}, func(reviewer string) error {
		events = append(events, "record:"+reviewer)
		return nil
	})
	if err != nil {
		t.Fatalf("delegate recording: %v", err)
	}
	want := []string{"record:" + worker, "seed:" + worker}
	if !slices.Equal(events, want) {
		t.Fatalf("the reviewer must be recorded before the task is sent: got %v, want %v", events, want)
	}
}

func TestDelegateWithPostureSetsPostureBeforeSeed(t *testing.T) {
	var events []string
	c := newPostureCoordinator(&events, &fakeCloser{}, func(string, string) error { return nil })

	worker, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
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

	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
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

	_, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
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

func TestDelegateRefusesAModeMorePermissiveThanTheCallerBeforeCreating(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newCappedPostureCoordinator("plan", "bypass", creator, &events)

	_, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "bypass")
	if !errors.Is(err, approval.ErrEscalation) {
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
	c := newCappedPostureCoordinator("", "plan", creator, &events)

	_, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "auto")
	if !errors.Is(err, approval.ErrEscalation) {
		t.Fatalf("a caller on the daemon default must not hand out a more permissive mode: got %v", err)
	}
	if creator.spec.Name != "" {
		t.Fatalf("the refused worker must not be created: %+v", creator.spec)
	}
}

func TestDelegateAcceptsAModeAsStrictAsTheCaller(t *testing.T) {
	var events []string
	c := newCappedPostureCoordinator("plan", "bypass", &fakeCreator{}, &events)

	worker, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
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
	c := newCappedPostureCoordinator("bypass", "bypass", &fakeCreator{}, &events)

	worker, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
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
	c := newCappedPostureCoordinator("plan", "bypass", &fakeCreator{}, &events)

	worker, err := c.Delegate(t.Context(), contracts.DelegateRequest{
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
	c := newCappedPostureCoordinator("bypass", "plan", &fakeCreator{}, &events)

	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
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
	c := newCappedPostureCoordinator("plan", "bypass", creator, &events)

	worker, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "plan")
	if err != nil {
		t.Fatalf("first delegation: %v", err)
	}
	c.Sessions = fakeLifecycle{
		sessionLister: fakeSessions{list: []Session{{Name: worker, Project: "proj", Worktree: "/wt/worker", Approvals: "plan"}}},
		workerCreator: creator,
		fakeCloser:    &fakeCloser{},
	}
	creator.spec = Worker{}

	_, err = c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
		FromSession: worker, ToAgent: "scripter", Task: "relance",
	}, "bypass")
	if !errors.Is(err, approval.ErrEscalation) {
		t.Fatalf("a plan worker must not delegate a bypass worker: got %v", err)
	}
	if creator.spec.Name != "" {
		t.Fatalf("the escalated worker must not be created: %+v", creator.spec)
	}
}

func TestDelegateRejectsAnUnknownModeBeforeCreating(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newCappedPostureCoordinator("bypass", "bypass", creator, &events)

	if _, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "yolo"); err == nil {
		t.Fatal("an unknown mode must be refused")
	}
	if creator.spec.Name != "" || len(events) != 0 {
		t.Fatalf("an unknown mode must create nothing: spec %+v events %v", creator.spec, events)
	}
}

func TestFanOutCapsEveryWorkerToTheCallerMode(t *testing.T) {
	var events []string
	c := newCappedPostureCoordinator("plan", "bypass", &fakeCreator{}, &events)

	if _, err := c.FanOut(t.Context(), contracts.FanOutRequest{FromSession: "lead", ToAgent: "scripter", Tasks: []string{"ecris"}}); err != nil {
		t.Fatalf("fanout: %v", err)
	}
	if want := []string{"posture:lead-scripter:plan", "seed:lead-scripter"}; !slices.Equal(events, want) {
		t.Fatalf("a fanned-out worker must not escape its lead's plan mode: got %v, want %v", events, want)
	}
}

func TestHandoffCapsTheNewSessionToTheCallerMode(t *testing.T) {
	var events []string
	c := newCappedPostureCoordinator("plan", "bypass", &fakeCreator{}, &events)

	if _, err := c.Handoff(t.Context(), contracts.HandoffRequest{FromSession: "lead", ToAgent: "scripter", Task: "passe"}); err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if want := []string{"posture:lead-scripter:plan", "seed:lead-scripter"}; !slices.Equal(events, want) {
		t.Fatalf("a handed-off session must not escape its lead's plan mode: got %v, want %v", events, want)
	}
}

func TestRouteCapsTheRoutedWorkerToTheCallerMode(t *testing.T) {
	var events []string
	c := newCappedPostureCoordinator("plan", "bypass", &fakeCreator{}, &events)
	c.Agents = fakeAgents{known: map[string]bool{"scripter": true}, roster: []Agent{{Name: "scripter", Tags: []string{"ecris"}}}}

	if _, _, err := c.Route(t.Context(), contracts.RouteRequest{FromSession: "lead", Task: "ecris"}); err != nil {
		t.Fatalf("route: %v", err)
	}
	if want := []string{"posture:lead-scripter:plan", "seed:lead-scripter"}; !slices.Equal(events, want) {
		t.Fatalf("a routed worker must not escape its lead's plan mode: got %v, want %v", events, want)
	}
}

func TestDelegateRefusesSmartUnderAcceptEditsBeforeCreating(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newCappedPostureCoordinator("accept-edits", "bypass", creator, &events)

	_, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "smart")
	if !errors.Is(err, approval.ErrEscalation) {
		t.Fatalf("smart is refused under accept-edits: got %v", err)
	}
	if creator.spec.Name != "" || len(events) != 0 {
		t.Fatalf("a refused worker must not be created: spec %+v events %v", creator.spec, events)
	}
}

func TestDelegateRefusesAcceptEditsUnderSmartBeforeCreating(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newCappedPostureCoordinator("smart", "bypass", creator, &events)

	_, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "accept-edits")
	if !errors.Is(err, approval.ErrEscalation) {
		t.Fatalf("accept-edits is refused under smart: got %v", err)
	}
	if creator.spec.Name != "" || len(events) != 0 {
		t.Fatalf("a refused worker must not be created: spec %+v events %v", creator.spec, events)
	}
}

func TestSpawnAbandonsTheWorkerWhenTheLeaderIsLoweredBeforeSeeding(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	closer := &fakeCloser{}
	postures := &fakePostures{standing: "bypass"}
	c := posturedCoordinator(Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Approvals: "bypass"}, creator, closer, postures, &events)
	postures.check = func(string, string, string) error {
		c.Sessions = fakeLifecycle{
			sessionLister: fakeSessions{list: []Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead", Approvals: "plan"}}},
			workerCreator: creator,
			fakeCloser:    closer,
		}
		return nil
	}

	_, err := c.DelegateWithPosture(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "bypass")
	if !errors.Is(err, approval.ErrEscalation) {
		t.Fatalf("a worker above the lowered leader must be refused: got %v", err)
	}
	if len(closer.closed) != 1 || closer.closed[0] != "lead-scripter" {
		t.Fatalf("the created worker must be closed after the refusal: closed %v", closer.closed)
	}
	if slices.ContainsFunc(events, func(e string) bool { return e == "seed:lead-scripter" || e == "posture:lead-scripter:bypass" }) {
		t.Fatalf("an overflowing worker must never be posted or seeded: %v", events)
	}
}
