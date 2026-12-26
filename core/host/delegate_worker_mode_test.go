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
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

func workerModeWorld(t *testing.T, vendor, leadApprovals string) (*coordinationWorld, *fakeLifecycle) {
	t.Helper()
	gateRegistry(t)
	lifecycle := &fakeLifecycle{}
	lead := leadSession()
	lead.Vendor, lead.Approvals = vendor, leadApprovals
	return newCoordinationWorld(lifecycle, lead), lifecycle
}

func keyedKey(err error) (localized.Key, bool) {
	var keyed localized.Keyed
	if !errors.As(err, &keyed) {
		return "", false
	}
	return keyed.MessageKey(), true
}

func TestDelegateRefusesAModeAnUnenforcedWorkerCannotHoldBeforeCreating(t *testing.T) {
	for _, tc := range []struct{ name, leadApprovals, asked string }{
		{name: "asked", leadApprovals: "bypass", asked: "ask"},
		{name: "inherited", leadApprovals: "ask"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world, lifecycle := workerModeWorld(t, "cypress", tc.leadApprovals)

			_, err := world.coordinator().DelegateWithPosture(t.Context(), contracts.DelegateRequest{
				FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
			}, tc.asked)
			if _, ok := errors.AsType[*approval.UnheldModeError](err); !ok {
				t.Fatalf("an unenforced vendor must refuse ask with the localized refusal: got %v", err)
			}
			if lifecycle.created != 0 || len(world.journal.events) != 0 {
				t.Fatalf("the refused worker must not be created or posted: created=%d events=%v", lifecycle.created, world.journal.events)
			}
		})
	}
}

func TestDelegateAcceptsAModeTheWorkerCanHold(t *testing.T) {
	for _, tc := range []struct{ name, vendor, asked string }{
		{name: "bypass on an unenforced worker", vendor: "cypress", asked: "bypass"},
		{name: "gated mode on an enforced worker", vendor: "banyan", asked: "ask"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world, _ := workerModeWorld(t, tc.vendor, "bypass")

			worker, err := world.coordinator().DelegateWithPosture(t.Context(), contracts.DelegateRequest{
				FromSession: "lead", ToAgent: "scripter", Task: "lis le module",
			}, tc.asked)
			if err != nil {
				t.Fatalf("%s must hold on %s: %v", tc.asked, tc.vendor, err)
			}
			if want := []string{"posture:" + worker + ":" + tc.asked, "seed:" + worker + "|lis le module"}; !slices.Equal(world.journal.events, want) {
				t.Fatalf("events: got %v, want %v", world.journal.events, want)
			}
		})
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
	set := postureSetter(st, ungatedBackend, func(context.Context, string) string { hooked = true; return "" })

	err := set(context.Background(), "w", "ask")
	if _, ok := errors.AsType[*approval.UnheldModeError](err); !ok {
		t.Fatalf("posture ask on an unenforced vendor: got %v", err)
	}
	if sess, _ := st.FindSession("w"); sess.Approvals != "" || hooked {
		t.Fatalf("a refused posture must change nothing: approvals=%q hooked=%v", sess.Approvals, hooked)
	}
}

func TestPostureRefusesPlanOnAnUnenforcedWorker(t *testing.T) {
	st := postureStore(t, "cypress")
	set := postureSetter(st, ungatedBackend, func(context.Context, string) string { return "" })

	if _, ok := errors.AsType[*approval.UnheldModeError](set(context.Background(), "w", "plan")); !ok {
		t.Fatal("plan on an unenforced vendor must be refused with the localized refusal")
	}
}

func TestPostureAcceptsBypassOnAnUnenforcedWorkerWithoutHooking(t *testing.T) {
	st := postureStore(t, "cypress")
	hooked := false
	set := postureSetter(st, ungatedBackend, func(context.Context, string) string { hooked = true; return "" })

	if err := set(context.Background(), "w", "bypass"); err != nil {
		t.Fatalf("posture bypass on an unenforced vendor: %v", err)
	}
	if sess, _ := st.FindSession("w"); sess.Approvals != "bypass" || hooked {
		t.Fatalf("bypass must be stored without writing a hook: approvals=%q hooked=%v", sess.Approvals, hooked)
	}
}

func TestPostureRefusesAnEnforcedWorkerWhoseHookFails(t *testing.T) {
	st := postureStore(t, "banyan")
	set := postureSetter(st, ungatedBackend, func(context.Context, string) string { return "hook refused" })

	err := set(context.Background(), "w", "ask")
	if key, ok := keyedKey(err); !ok || key != clitext.HostFaultPostureHook {
		t.Fatalf("a failed hook must refuse the posture with the localized hook failure: got %v", err)
	}
}

func TestPostureAcceptsAnEnforcedWorkerWhenTheHookWrites(t *testing.T) {
	st := postureStore(t, "banyan")
	set := postureSetter(st, ungatedBackend, func(context.Context, string) string { return "" })

	if err := set(context.Background(), "w", "ask"); err != nil {
		t.Fatalf("posture ask on an enforced vendor: %v", err)
	}
}

type spawnPath struct {
	name  string
	spawn func(*coordination.Coordinator) error
}

func spawnPathsWithoutApprovals() []spawnPath {
	return []spawnPath{
		{name: "delegate", spawn: func(c *coordination.Coordinator) error {
			_, err := c.Delegate(context.Background(), contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "lis"})
			return err
		}},
		{name: "handoff", spawn: func(c *coordination.Coordinator) error {
			_, err := c.Handoff(context.Background(), contracts.HandoffRequest{FromSession: "lead", ToAgent: "scripter", Task: "lis"})
			return err
		}},
		{name: "fanout", spawn: func(c *coordination.Coordinator) error {
			_, err := c.FanOut(context.Background(), contracts.FanOutRequest{FromSession: "lead", ToAgent: "scripter", Tasks: []string{"lis"}})
			return err
		}},
		{name: "route", spawn: func(c *coordination.Coordinator) error {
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

func spawnOnBackend(t *testing.T, tc spawnBackendCase, path spawnPath) (*fakeLifecycle, []string, error) {
	t.Helper()
	world, lifecycle := workerModeWorld(t, tc.leadVendor, "plan")
	world.hire(agent.Agent{Name: "scripter", Backend: tc.agentBackend, Tags: []string{"lis"}})
	err := path.spawn(world.coordinator())
	return lifecycle, world.journal.events, err
}

func TestEverySpawnPathAcceptsTheCapOnABackendThatEnforcesIt(t *testing.T) {
	for _, tc := range []spawnBackendCase{
		{name: "inherited from the lead", leadVendor: "banyan", wantVendor: "banyan"},
		{name: "named by the agent", leadVendor: "cypress", agentBackend: "banyan"},
	} {
		for _, path := range spawnPathsWithoutApprovals() {
			t.Run(tc.name+"/"+path.name, func(t *testing.T) {
				lifecycle, events, err := spawnOnBackend(t, tc, path)
				if err != nil {
					t.Fatalf("plan on a backend that holds it was refused: %v", err)
				}
				if want := []string{"posture:lead-scripter:plan", "seed:lead-scripter|lis"}; !slices.Equal(events, want) {
					t.Fatalf("events = %v, want %v", events, want)
				}
				if lifecycle.vendor != tc.wantVendor {
					t.Fatalf("created on vendor %q, want %q", lifecycle.vendor, tc.wantVendor)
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
				lifecycle, events, err := spawnOnBackend(t, tc, path)
				if _, ok := errors.AsType[*approval.UnheldModeError](err); !ok {
					t.Fatalf("plan on a backend that cannot hold it = %v, want the localized refusal", err)
				}
				if lifecycle.created != 0 || len(events) != 0 {
					t.Fatalf("the refused worker must not be created: created=%d events=%v", lifecycle.created, events)
				}
			})
		}
	}
}
