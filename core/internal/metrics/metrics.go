// Package metrics is a lightweight in-process metrics registry (atomic counters
// plus a bounded latency reservoir, stdlib only). It is surfaced through the
// existing health snapshot rather than a separate metrics stack. A nil *Registry
// is a no-op, so call sites can hold an optional registry without nil guards.
package metrics

import (
	"cmp"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const reservoirCap = 256

// Registry accumulates runtime counters and remote-call latencies. Safe for
// concurrent use; the zero value is unusable; use NewRegistry.
type Registry struct {
	turnsStarted   atomic.Int64
	turnsCompleted atomic.Int64
	turnsAbandoned atomic.Int64
	bridgeRestarts atomic.Int64
	remoteAttempts atomic.Int64
	remoteFailures atomic.Int64

	mu       sync.Mutex
	latency  []int64
	latCount int64
	latNext  int

	commandMu sync.Mutex
	commands  map[commandKey]int64
}

type commandKey struct {
	outcome string
	role    string
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry { return &Registry{} }

// TurnStarted records that a turn began.
func (r *Registry) TurnStarted() {
	if r != nil {
		r.turnsStarted.Add(1)
	}
}

// TurnCompleted records that a turn finished.
func (r *Registry) TurnCompleted() {
	if r != nil {
		r.turnsCompleted.Add(1)
	}
}

// TurnAbandoned records that a turn was abandoned.
func (r *Registry) TurnAbandoned() {
	if r != nil {
		r.turnsAbandoned.Add(1)
	}
}

// BridgeRestart records a bridge restart.
func (r *Registry) BridgeRestart() {
	if r != nil {
		r.bridgeRestarts.Add(1)
	}
}

// RemoteAttempt records an attempt to reach a remote host.
func (r *Registry) RemoteAttempt() {
	if r != nil {
		r.remoteAttempts.Add(1)
	}
}

// RemoteFailure records a failed remote call.
func (r *Registry) RemoteFailure() {
	if r != nil {
		r.remoteFailures.Add(1)
	}
}

// RemoteLatency records one remote-call round-trip into the bounded reservoir.
func (r *Registry) RemoteLatency(latency time.Duration) {
	if r == nil {
		return
	}
	millis := latency.Milliseconds()
	r.mu.Lock()
	if len(r.latency) < reservoirCap {
		r.latency = append(r.latency, millis)
	} else {
		r.latency[r.latNext] = millis
		r.latNext = (r.latNext + 1) % reservoirCap
	}
	r.latCount++
	r.mu.Unlock()
}

// DeviceCommand counts one remote command of a device by its outcome and the role
// the device held. The labels are bounded: no device identifier is a label.
func (r *Registry) DeviceCommand(outcome, role string) {
	if r == nil {
		return
	}
	r.commandMu.Lock()
	defer r.commandMu.Unlock()
	if r.commands == nil {
		r.commands = make(map[commandKey]int64)
	}
	r.commands[commandKey{outcome: outcome, role: role}]++
}

// DeviceCommandCount is the number of remote commands with one outcome and one role.
type DeviceCommandCount struct {
	Outcome string `json:"outcome"`
	Role    string `json:"role"`
	Count   int64  `json:"count"`
}

// Latency summarizes the remote-call latency reservoir.
type Latency struct {
	Count int64 `json:"count"`
	P50MS int64 `json:"p50_ms"`
	P95MS int64 `json:"p95_ms"`
}

// Snapshot is an immutable view of the registry, embedded in the health surface.
type Snapshot struct {
	TurnsStarted   int64                `json:"turns_started"`
	TurnsCompleted int64                `json:"turns_completed"`
	TurnsAbandoned int64                `json:"turns_abandoned"`
	BridgeRestarts int64                `json:"bridge_restarts"`
	RemoteAttempts int64                `json:"remote_attempts"`
	RemoteFailures int64                `json:"remote_failures"`
	RemoteLatency  Latency              `json:"remote_latency"`
	DeviceCommands []DeviceCommandCount `json:"device_commands,omitempty"`
}

// Snapshot returns a point-in-time copy of the metrics.
func (r *Registry) Snapshot() Snapshot {
	if r == nil {
		return Snapshot{}
	}
	r.mu.Lock()
	samples := append([]int64(nil), r.latency...)
	count := r.latCount
	r.mu.Unlock()
	return Snapshot{
		TurnsStarted:   r.turnsStarted.Load(),
		TurnsCompleted: r.turnsCompleted.Load(),
		TurnsAbandoned: r.turnsAbandoned.Load(),
		BridgeRestarts: r.bridgeRestarts.Load(),
		RemoteAttempts: r.remoteAttempts.Load(),
		RemoteFailures: r.remoteFailures.Load(),
		RemoteLatency:  Latency{Count: count, P50MS: percentile(samples, percentileP50), P95MS: percentile(samples, percentileP95)},
		DeviceCommands: r.deviceCommands(),
	}
}

func (r *Registry) deviceCommands() []DeviceCommandCount {
	r.commandMu.Lock()
	defer r.commandMu.Unlock()
	if len(r.commands) == 0 {
		return nil
	}
	counts := make([]DeviceCommandCount, 0, len(r.commands))
	for key, count := range r.commands {
		counts = append(counts, DeviceCommandCount{Outcome: key.outcome, Role: key.role, Count: count})
	}
	slices.SortFunc(counts, func(a, b DeviceCommandCount) int {
		return cmp.Or(cmp.Compare(a.Outcome, b.Outcome), cmp.Compare(a.Role, b.Role))
	})
	return counts
}

const (
	percentileP50   = 50
	percentileP95   = 95
	percentileScale = 100
)

func percentile(samples []int64, pct int) int64 {
	if len(samples) == 0 {
		return 0
	}
	slices.Sort(samples)
	rank := (pct*len(samples) + percentileScale - 1) / percentileScale
	rank = max(rank, 1)
	rank = min(rank, len(samples))
	return samples[rank-1]
}
