package metrics

import (
	"testing"
	"time"
)

func TestCountersAccumulate(t *testing.T) {
	r := NewRegistry()
	r.TurnStarted()
	r.TurnStarted()
	r.TurnCompleted()
	r.TurnAbandoned()
	r.BridgeRestart()
	r.RemoteAttempt()
	r.RemoteAttempt()
	r.RemoteFailure()

	s := r.Snapshot()
	if s.TurnsStarted != 2 || s.TurnsCompleted != 1 || s.TurnsAbandoned != 1 {
		t.Fatalf("turn counters wrong: %+v", s)
	}
	if s.BridgeRestarts != 1 {
		t.Fatalf("bridge restarts = %d, want 1", s.BridgeRestarts)
	}
	if s.RemoteAttempts != 2 || s.RemoteFailures != 1 {
		t.Fatalf("remote counters wrong: %+v", s)
	}
}

func TestRemoteLatencyPercentiles(t *testing.T) {
	r := NewRegistry()
	for _, ms := range []int64{10, 20, 30, 40, 50} {
		r.RemoteLatency(time.Duration(ms) * time.Millisecond)
	}
	s := r.Snapshot()
	if s.RemoteLatency.Count != 5 {
		t.Fatalf("latency count = %d, want 5", s.RemoteLatency.Count)
	}
	if s.RemoteLatency.P50MS != 30 {
		t.Fatalf("p50 = %d, want 30", s.RemoteLatency.P50MS)
	}
	if s.RemoteLatency.P95MS != 50 {
		t.Fatalf("p95 = %d, want 50", s.RemoteLatency.P95MS)
	}
}

func TestEmptyLatencyIsZero(t *testing.T) {
	s := NewRegistry().Snapshot()
	if s.RemoteLatency.Count != 0 || s.RemoteLatency.P50MS != 0 || s.RemoteLatency.P95MS != 0 {
		t.Fatalf("empty latency should be zero, got %+v", s.RemoteLatency)
	}
}

func TestNilRegistryIsNoOp(t *testing.T) {
	var r *Registry
	r.TurnStarted()
	r.TurnCompleted()
	r.TurnAbandoned()
	r.BridgeRestart()
	r.RemoteAttempt()
	r.RemoteFailure()
	r.RemoteLatency(time.Second)
	r.DeviceCommand("accepted", "owner")
	got := r.Snapshot()
	if got.TurnsStarted != 0 || got.TurnsCompleted != 0 || got.TurnsAbandoned != 0 || got.BridgeRestarts != 0 || got.RemoteAttempts != 0 || got.RemoteFailures != 0 || got.RemoteLatency != (Latency{}) || got.DeviceCommands != nil {
		t.Fatalf("nil registry snapshot should be zero, got %+v", got)
	}
}

func TestDeviceCommandsCountByOutcomeAndRole(t *testing.T) {
	r := NewRegistry()
	r.DeviceCommand("accepted", "owner")
	r.DeviceCommand("accepted", "owner")
	r.DeviceCommand("refused_role", "observer")

	got := r.Snapshot().DeviceCommands
	want := []DeviceCommandCount{
		{Outcome: "accepted", Role: "owner", Count: 2},
		{Outcome: "refused_role", Role: "observer", Count: 1},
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
