package coordinationview

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

// Postures rules the approval mode of a worker. Standing reads the mode every session has by default, Assign gives a worker its own.
type Postures struct {
	Gates    approval.Gates
	Standing func() string
	Assign   func(ctx context.Context, worker, mode string) error
}

// Grant returns the mode a worker of leadMode gets when it asks for requested.
func (p Postures) Grant(leadMode, requested string) (string, error) {
	return approval.NewDelegation(leadMode, p.Standing()).Grant(requested)
}

// Allow refuses a granted mode that goes beyond what leadMode allows.
func (p Postures) Allow(leadMode, granted string) error {
	return approval.NewDelegation(leadMode, p.Standing()).Allow(granted)
}

// Check refuses a mode the backend of the worker cannot hold.
func (p Postures) Check(worker, vendor, mode string) error {
	return p.Gates.CheckWorker(worker, vendor, mode)
}

// Set gives a worker its mode.
func (p Postures) Set(ctx context.Context, worker, mode string) error {
	return p.Assign(ctx, worker, mode)
}
