//go:build !windows

package host

import (
	"slices"

	"github.com/Herrscherd/herrscher-contracts/connector"
)

func (r *memoryRemote) snapshot() ([]string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.put), r.invites
}

func (r *memoryRemote) signedBy() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.authors)
}

func (r *memoryRemote) occupations() ([]connector.Occupation, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seen), r.capped
}
