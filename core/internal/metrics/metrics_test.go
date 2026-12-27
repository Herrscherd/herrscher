package metrics

import "testing"

func TestCountersAccumulate(t *testing.T) {
	r := NewRegistry()
	r.TurnStarted()
	r.TurnStarted()
	r.TurnCompleted()
	r.TurnAbandoned()
	r.BridgeRestart()

	s := r.Snapshot()
	if s.TurnsStarted != 2 || s.TurnsCompleted != 1 || s.TurnsAbandoned != 1 {
		t.Fatalf("turn counters wrong: %+v", s)
	}
	if s.BridgeRestarts != 1 {
		t.Fatalf("bridge restarts = %d, want 1", s.BridgeRestarts)
	}
}

func TestNilRegistryIsNoOp(t *testing.T) {
	var r *Registry
	r.TurnStarted()
	r.TurnCompleted()
	r.TurnAbandoned()
	r.BridgeRestart()
	r.DeviceCommand("accepted", "owner")
	got := r.Snapshot()
	if got.TurnsStarted != 0 || got.TurnsCompleted != 0 || got.TurnsAbandoned != 0 || got.BridgeRestarts != 0 || got.DeviceCommands != nil {
		t.Fatalf("nil registry snapshot should be zero, got %+v", got)
	}
}

func TestDeviceCommandsCountByOutcomeAndRole(t *testing.T) {
	r := NewRegistry()
	r.DeviceCommand("accepted", "owner")
	r.DeviceCommand("accepted", "owner")
	r.DeviceCommand("refused_role", "viewer")

	got := r.Snapshot().DeviceCommands
	want := []DeviceCommandCount{
		{Outcome: "accepted", Role: "owner", Count: 2},
		{Outcome: "refused_role", Role: "viewer", Count: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("device commands = %+v, want %+v", got, want)
	}
	for idx := range want {
		if got[idx] != want[idx] {
			t.Fatalf("device commands[%d] = %+v, want %+v", idx, got[idx], want[idx])
		}
	}
}

func TestNilRegistryCountsNoDeviceCommand(t *testing.T) {
	var r *Registry
	r.DeviceCommand("accepted", "owner")
	if got := r.Snapshot().DeviceCommands; got != nil {
		t.Fatalf("nil registry counted %+v", got)
	}
}
