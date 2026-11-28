package state

import "fmt"

// HostSlot is one place on a host, held from the moment a session is admitted to it until that session is recorded
// or the admission is abandoned. It is what makes a session cap hold between concurrent creates: the count of live
// sessions and held slots is read and grown under the same lock.
type HostSlot struct {
	st   *State
	host string
	held bool
}

// ReserveHostSlot takes a place on host name. With a positive limit it refuses when the live sessions on the host and
// the slots already held reach the limit. A zero limit reserves without a cap, so the count stays true for the
// operator's view of the host.
func (s *State) ReserveHostSlot(name string, limit int) (*HostSlot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken := s.liveSessionsOnLocked(name) + s.hostSlots[name]
	if limit > 0 && taken >= limit {
		return nil, fmt.Errorf("%w: host %q holds %d of %d sessions", ErrHostFull, name, taken, limit)
	}
	if s.hostSlots == nil {
		s.hostSlots = make(map[string]int)
	}
	s.hostSlots[name]++
	return &HostSlot{st: s, host: name, held: true}, nil
}

// NoHostSlot is the place held by a host that needs none, such as this machine.
func NoHostSlot() *HostSlot { return &HostSlot{} }

// Release gives the place back. It is safe on a nil slot and after the slot was already released or converted.
func (h *HostSlot) Release() {
	if h == nil || h.st == nil {
		return
	}
	h.st.mu.Lock()
	defer h.st.mu.Unlock()
	h.releaseLocked()
}

func (h *HostSlot) releaseLocked() {
	if h == nil || !h.held {
		return
	}
	h.held = false
	h.st.hostSlots[h.host]--
	if h.st.hostSlots[h.host] <= 0 {
		delete(h.st.hostSlots, h.host)
	}
}

// AddSessionInSlot records sess and converts slot into the session's own place in the same step, so the count never
// dips or doubles while the record is written. A nil slot records the session without one.
func (s *State) AddSessionInSlot(sess Session, slot *HostSlot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	slot.releaseLocked()
	return s.addSessionLocked(sess)
}
