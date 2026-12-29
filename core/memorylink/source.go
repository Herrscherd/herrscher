// Package memorylink is how the daemon, its commands and its sessions reach their memory: built in this process, or
// served by a plugin-host announced over NATS.
package memorylink

import (
	"context"
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

// Source is where a memory comes from. Borrow lends it until the closer is closed; Explain tells what a failure of a
// call on it means.
type Source interface {
	Borrow(ctx context.Context) (memory.Memory, io.Closer, error)
	Explain(cause error) error
}

// Refused is the source of a caller that may open no memory, for the reason it answers.
type Refused struct {
	reason error
}

// Refuse returns the source that answers reason to every borrower.
func Refuse(reason error) Refused { return Refused{reason: reason} }

// Borrow answers why no memory is lent.
func (r Refused) Borrow(context.Context) (memory.Memory, io.Closer, error) {
	return nil, nil, r.reason
}

// Explain returns cause as it is.
func (Refused) Explain(cause error) error { return cause }

// Lend returns the lender that borrows from source for the time of one use.
func Lend(source Source) plugin.MemoryLender {
	return func(ctx context.Context, use func(memory.Memory) (contracts.Result, error)) (contracts.Result, error) {
		mem, release, err := source.Borrow(ctx)
		if err != nil {
			return contracts.Result{}, err
		}
		defer obs.CloseRead(release)
		result, err := use(mem)
		return result, source.Explain(err)
	}
}
