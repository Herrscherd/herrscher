//go:build !windows

package host

import (
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

func (r *memoryRemote) occupations() ([]contracts.Occupation, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seen), r.capped
}
