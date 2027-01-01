// Package metrics is a lightweight in-process metrics registry (atomic
// counters, stdlib only). It is surfaced through the
// existing health snapshot rather than a separate metrics stack. A nil *Registry
// is a no-op, so call sites can hold an optional registry without nil guards.
package metrics

import (
	"cmp"
	"slices"
	"sync"
	"sync/atomic"
)

// Registry accumulates runtime counters. Safe for
// concurrent use; the zero value is unusable; use NewRegistry.
type Registry struct {
	turnsStarted   atomic.Int64
	turnsCompleted atomic.Int64
	turnsAbandoned atomic.Int64
	bridgeRestarts atomic.Int64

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

// Snapshot is an immutable view of the registry, embedded in the health surface.
type Snapshot struct {
	TurnsStarted   int64                `json:"turns_started"`
	TurnsCompleted int64                `json:"turns_completed"`
	TurnsAbandoned int64                `json:"turns_abandoned"`
	BridgeRestarts int64                `json:"bridge_restarts"`
	DeviceCommands []DeviceCommandCount `json:"device_commands,omitempty"`
}

// Snapshot returns a point-in-time copy of the metrics.
func (r *Registry) Snapshot() Snapshot {
	if r == nil {
		return Snapshot{}
	}
	return Snapshot{
		TurnsStarted:   r.turnsStarted.Load(),
		TurnsCompleted: r.turnsCompleted.Load(),
		TurnsAbandoned: r.turnsAbandoned.Load(),
		BridgeRestarts: r.bridgeRestarts.Load(),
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
