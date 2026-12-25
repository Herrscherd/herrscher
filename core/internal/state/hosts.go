package state

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

// KnownHostsFile names the dedicated known_hosts file of host name, beside the state file.
func (s *State) KnownHostsFile(name string) string {
	return filepath.Join(filepath.Dir(s.path), "known_hosts", knownHostsStem(name)+".known_hosts")
}

// SnapshotHosts returns a copy of the registered hosts. A copy, not the slice:
// callers iterate it outside the mutex.
func (s *State) SnapshotHosts() []fleet.Host {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]fleet.Host(nil), s.Hosts...)
}

// FindHost returns the record named name. [fleet.Local] is never one: it needs no
// record, and giving it one would let an operator redefine what "here" means.
func (s *State) FindHost(name string) (fleet.Host, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Hosts {
		if s.Hosts[idx].Name == name {
			return s.Hosts[idx], true
		}
	}
	return fleet.Host{}, false
}

// AddHost registers a new host. It refuses a name that is already taken, so two adds cannot overwrite each other.
func (s *State) AddHost(host fleet.Host) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Hosts {
		if s.Hosts[idx].Name == host.Name {
			return fmt.Errorf("%w: %q", fleet.ErrExists, host.Name)
		}
	}
	previous := slices.Clone(s.Hosts)
	s.Hosts = append(s.Hosts, host)
	s.issueHostToken(host.Name)
	return s.saveOrRevertLocked(func() {
		s.Hosts = previous
		delete(s.hostTokens, host.Name)
	})
}

// UpdateHost applies change to the stored record of name, under the state lock, and saves the result. change sees
// the current record, so it changes only the fields its command owns and leaves the others as they are. It must not
// do I/O: the lock is held while it runs.
func (s *State) UpdateHost(name string, change func(*fleet.Host) error) (fleet.Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updateHostLocked(name, change)
}

// UpdateHostAt applies change as [State.UpdateHost] does, but only while name is still the host generation names.
func (s *State) UpdateHostAt(name string, generation uint64, change func(*fleet.Host) error) (fleet.Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token, present := s.hostTokens[name]; !present || token != generation {
		return fleet.Host{}, fleet.ErrReplaced
	}
	return s.updateHostLocked(name, change)
}

func (s *State) updateHostLocked(name string, change func(*fleet.Host) error) (fleet.Host, error) {
	for idx := range s.Hosts {
		if s.Hosts[idx].Name != name {
			continue
		}
		updated := s.Hosts[idx]
		if err := change(&updated); err != nil {
			return fleet.Host{}, err
		}
		return updated, setAndSaveLocked(s, &s.Hosts[idx], updated)
	}
	return fleet.Host{}, fmt.Errorf("%w: %q", fleet.ErrUnknown, name)
}

// RemoveHost drops a host and reports whether it was there, notifying observers once saved.
func (s *State) RemoveHost(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Hosts {
		if s.Hosts[idx].Name != name {
			continue
		}
		previous := slices.Clone(s.Hosts)
		previousToken := s.hostTokens[name]
		s.Hosts = append(s.Hosts[:idx], s.Hosts[idx+1:]...)
		delete(s.hostTokens, name)
		if err := s.saveOrRevertLocked(func() {
			s.Hosts = previous
			s.hostTokens[name] = previousToken
		}); err != nil {
			return true, err
		}
		return true, nil
	}
	return false, nil
}

func (s *State) issueHostToken(name string) {
	if s.hostTokens == nil {
		s.hostTokens = make(map[string]uint64, len(s.Hosts))
	}
	s.hostTokenSeq++
	s.hostTokens[name] = s.hostTokenSeq
}

func (s *State) issueLoadedHostTokens() {
	for idx := range s.Hosts {
		s.issueHostToken(s.Hosts[idx].Name)
	}
}

// HostGeneration returns the generation token of the host registered as name, or 0 when none is; tokens are never reused.
func (s *State) HostGeneration(name string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hostTokens[name]
}

// HostGenerations returns a copy of the generation token of every registered host, read in one step.
func (s *State) HostGenerations() map[string]uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.hostTokens)
}

// SessionsOn counts the live sessions placed on host name. Archived sessions hold
// no process, so they take no slot.
func (s *State) SessionsOn(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.liveSessionsOnLocked(name)
}

// SessionsPlacedOn returns the names of the sessions placed on host name, archived ones included.
func (s *State) SessionsPlacedOn(name string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var names []string
	for idx := range s.Sessions {
		if s.Sessions[idx].Host == name {
			names = append(names, s.Sessions[idx].Name)
		}
	}
	return names
}

func (s *State) liveSessionsOnLocked(name string) int {
	count := 0
	for idx := range s.Sessions {
		if s.Sessions[idx].Host == name && !s.Sessions[idx].Archived {
			count++
		}
	}
	return count
}

func knownHostsStem(name string) string {
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:])
}
