package host

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

func newWorkerModeCoordinator(t *testing.T, vendor, leadApprovals string, creator *fakeCreator, events *[]string) *coordinator {
	t.Helper()
	gateRegistry(t)
	c := newCappedPostureCoordinator(t, leadApprovals, "bypass", creator, events)
	c.sessions = fakeSessions{list: []state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead", Approvals: leadApprovals, Vendor: vendor}}}
	c.workerMode = func(name, workerVendor, mode string) error {
		return manager.CheckWorkerMode(GateFor, name, workerVendor, mode)
	}
	return c
}

func keyedKey(err error) (localized.Key, bool) {
	var keyed localized.Keyed
	if !errors.As(err, &keyed) {
		return "", false
	}
	return keyed.MessageKey(), true
}

func TestDelegateRefusesAGatedModeAnUnenforcedWorkerCannotHoldBeforeCreating(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newWorkerModeCoordinator(t, "cypress", "bypass", creator, &events)

	_, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "ask")
	if key, ok := keyedKey(err); !ok || key != clitext.SessionModeUnsupported {
		t.Fatalf("an unenforced vendor must refuse ask with the localized refusal: got %v", err)
	}
	if creator.spec.Name != "" || len(events) != 0 {
		t.Fatalf("the refused worker must not be created or posted: spec=%+v events=%v", creator.spec, events)
	}
}

func TestDelegateRefusesAnInheritedModeAnUnenforcedWorkerCannotHold(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newWorkerModeCoordinator(t, "cypress", "ask", creator, &events)

	_, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "")
	if err == nil {
		t.Fatal("a stricter caller on an unenforced vendor must not hand out a worker that ignores its mode")
	}
	if creator.spec.Name != "" || len(events) != 0 {
		t.Fatalf("the refused worker must not be created: spec=%+v events=%v", creator.spec, events)
	}
}

func TestDelegateAcceptsBypassOnAnUnenforcedWorker(t *testing.T) {
	var events []string
	c := newWorkerModeCoordinator(t, "cypress", "bypass", &fakeCreator{}, &events)

	worker, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "bypass")
	if err != nil {
		t.Fatalf("bypass gates nothing, so it holds on any vendor: %v", err)
	}
	if want := []string{"posture:" + worker + ":bypass", "seed:" + worker}; !slices.Equal(events, want) {
		t.Fatalf("events: got %v, want %v", events, want)
	}
}

func TestDelegateAcceptsAGatedModeOnAnEnforcedWorker(t *testing.T) {
	var events []string
	c := newWorkerModeCoordinator(t, "banyan", "bypass", &fakeCreator{}, &events)

	if _, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "ask"); err != nil {
		t.Fatalf("an enforcing vendor holds ask: %v", err)
	}
}

func postureStore(t *testing.T, vendor string) *state.State {
	t.Helper()
	gateRegistry(t)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "w", Vendor: vendor}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestPostureRefusesAGatedModeOnAnUnenforcedWorkerAndKeepsItsMode(t *testing.T) {
	st := postureStore(t, "cypress")
	hooked := false
	set := postureSetter(st, func(context.Context, string) string { hooked = true; return "" })

	err := set(context.Background(), "w", "ask")
	if key, ok := keyedKey(err); !ok || key != clitext.SessionModeUnsupported {
		t.Fatalf("posture ask on an unenforced vendor: got %v", err)
	}
	if sess, _ := st.FindSession("w"); sess.Approvals != "" || hooked {
		t.Fatalf("a refused posture must change nothing: approvals=%q hooked=%v", sess.Approvals, hooked)
	}
}

func TestPostureRefusesPlanOnAnUnenforcedWorker(t *testing.T) {
	st := postureStore(t, "cypress")
	set := postureSetter(st, func(context.Context, string) string { return "" })

	if key, ok := keyedKey(set(context.Background(), "w", "plan")); !ok || key != clitext.SessionModeUnsupported {
		t.Fatal("plan on an unenforced vendor must be refused with the localized refusal")
	}
}

func TestPostureAcceptsBypassOnAnUnenforcedWorkerWithoutHooking(t *testing.T) {
	st := postureStore(t, "cypress")
	hooked := false
	set := postureSetter(st, func(context.Context, string) string { hooked = true; return "" })

	if err := set(context.Background(), "w", "bypass"); err != nil {
		t.Fatalf("posture bypass on an unenforced vendor: %v", err)
	}
	if sess, _ := st.FindSession("w"); sess.Approvals != "bypass" || hooked {
		t.Fatalf("bypass must be stored without writing a hook: approvals=%q hooked=%v", sess.Approvals, hooked)
	}
}

func TestPostureRefusesAnEnforcedWorkerWhoseHookFails(t *testing.T) {
	st := postureStore(t, "banyan")
	set := postureSetter(st, func(context.Context, string) string { return "hook refused" })

	err := set(context.Background(), "w", "ask")
	if key, ok := keyedKey(err); !ok || key != clitext.HostFaultPostureHook {
		t.Fatalf("a failed hook must refuse the posture with the localized hook failure: got %v", err)
	}
}

func TestPostureAcceptsAnEnforcedWorkerWhenTheHookWrites(t *testing.T) {
	st := postureStore(t, "banyan")
	set := postureSetter(st, func(context.Context, string) string { return "" })

	if err := set(context.Background(), "w", "ask"); err != nil {
		t.Fatalf("posture ask on an enforced vendor: %v", err)
	}
}

func TestSpawnClosesTheWorkerWhenItsPostureFailsAfterCreation(t *testing.T) {
	var events []string
	c := newWorkerModeCoordinator(t, "banyan", "bypass", &fakeCreator{}, &events)
	closer := &fakeCloser{}
	c.closer = closer
	postureErr := errors.New("approval hook refused the mode")
	c.posture = func(context.Context, string, string) error { return postureErr }

	_, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
	}, "ask")
	if !errors.Is(err, postureErr) {
		t.Fatalf("the posture failure must reach the caller: got %v", err)
	}
	if len(closer.closed) != 1 || closer.closed[0] != "lead-scripter" {
		t.Fatalf("the worker must be closed by force after a failed posture: closed %v", closer.closed)
	}
	if slices.Contains(events, "seed:lead-scripter") {
		t.Fatal("a worker whose posture failed must never receive its task")
	}
}

func TestDelegateToABackendAgentChecksTheModeAgainstItsBackend(t *testing.T) {
	var events []string
	creator := &fakeCreator{}
	c := newWorkerModeCoordinator(t, "cypress", "bypass", creator, &events)
	c.agents = fakeAgents{profiles: map[string]agent.Agent{"scripter": {Name: "scripter", Backend: "banyan"}}}

	var checked string
	enforce := c.workerMode
	c.workerMode = func(name, vendor, mode string) error {
		checked = vendor
		return enforce(name, vendor, mode)
	}

	if _, err := c.DelegateWithPosture(context.Background(), contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "lis"}, "ask"); err != nil {
		t.Fatalf("ask on a worker whose backend enforces it was refused before creation: %v", err)
	}
	if checked != "banyan" {
		t.Fatalf("the mode must be checked against the backend the agent names: got %q", checked)
	}
}

type spawnPath struct {
	name  string
	spawn func(*coordinator) error
}

func spawnPathsWithoutApprovals() []spawnPath {
	return []spawnPath{
		{name: "delegate", spawn: func(c *coordinator) error {
			_, err := c.Delegate(context.Background(), contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "lis"})
			return err
		}},
		{name: "handoff", spawn: func(c *coordinator) error {
			_, err := c.Handoff(context.Background(), contracts.HandoffRequest{FromSession: "lead", ToAgent: "scripter", Task: "lis"})
			return err
		}},
		{name: "fanout", spawn: func(c *coordinator) error {
			_, err := c.FanOut(context.Background(), contracts.FanOutRequest{FromSession: "lead", ToAgent: "scripter", Tasks: []string{"lis"}})
			return err
		}},
		{name: "route", spawn: func(c *coordinator) error {
			_, _, err := c.Route(context.Background(), contracts.RouteRequest{FromSession: "lead", Task: "lis"})
			return err
		}},
	}
}

type spawnBackendCase struct {
	name         string
	leadVendor   string
	agentBackend string
	wantVendor   string
}

func spawnOnBackend(t *testing.T, tc spawnBackendCase, path spawnPath) (*fakeCreator, []string, error) {
	t.Helper()
	var events []string
	creator := &fakeCreator{}
	c := newWorkerModeCoordinator(t, tc.leadVendor, "plan", creator, &events)
	scripter := agent.Agent{Name: "scripter", Backend: tc.agentBackend, Tags: []string{"lis"}}
	c.agents = fakeAgents{profiles: map[string]agent.Agent{"scripter": scripter}, roster: []agent.Agent{scripter}}
	err := path.spawn(c)
	return creator, events, err
}

func TestEverySpawnPathAcceptsTheCapOnABackendThatEnforcesIt(t *testing.T) {
	for _, tc := range []spawnBackendCase{
		{name: "inherited from the lead", leadVendor: "banyan", wantVendor: "banyan"},
		{name: "named by the agent", leadVendor: "cypress", agentBackend: "banyan"},
	} {
		for _, path := range spawnPathsWithoutApprovals() {
			t.Run(tc.name+"/"+path.name, func(t *testing.T) {
				creator, events, err := spawnOnBackend(t, tc, path)
				if err != nil {
					t.Fatalf("plan on a backend that holds it was refused: %v", err)
				}
				if want := []string{"posture:lead-scripter:plan", "seed:lead-scripter"}; !slices.Equal(events, want) {
					t.Fatalf("events = %v, want %v", events, want)
				}
				if creator.vendor != tc.wantVendor {
					t.Fatalf("created on vendor %q, want %q", creator.vendor, tc.wantVendor)
				}
			})
		}
	}
}

func TestEverySpawnPathRefusesTheCapOnABackendThatCannotEnforceIt(t *testing.T) {
	for _, tc := range []spawnBackendCase{
		{name: "inherited from the lead", leadVendor: "cypress"},
		{name: "named by the agent", leadVendor: "banyan", agentBackend: "cypress"},
	} {
		for _, path := range spawnPathsWithoutApprovals() {
			t.Run(tc.name+"/"+path.name, func(t *testing.T) {
				creator, events, err := spawnOnBackend(t, tc, path)
				if key, ok := keyedKey(err); !ok || key != clitext.SessionModeUnsupported {
					t.Fatalf("plan on a backend that cannot hold it = %v, want the localized refusal", err)
				}
				if creator.spec.Name != "" || len(events) != 0 {
					t.Fatalf("the refused worker must not be created: spec=%+v events=%v", creator.spec, events)
				}
			})
		}
	}
}
