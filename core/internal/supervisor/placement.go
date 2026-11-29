package supervisor

import (
	"errors"
	"fmt"

	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errHostNotPinned = errors.New("pinned without a known_hosts file")

// Placement is what the supervisor needs to know about a host to launch there.
type Placement struct {
	SSH        string
	Bin        string
	HostKey    string
	KnownHosts string
	BinSHA256  string
}

func (s *Supervisor) placementFor(sess state.Session) (Placement, error) {
	if s.hosts == nil {
		return Placement{}, fmt.Errorf("session %q wants host %q: %w", sess.Name, sess.Host, errUnknownHost)
	}
	hostPlacement, ok := s.hosts(sess.Host)
	if !ok {
		return Placement{}, fmt.Errorf("session %q wants host %q: %w", sess.Name, sess.Host, errUnknownHost)
	}
	if hostPlacement.HostKey != "" && hostPlacement.KnownHosts == "" {
		return Placement{}, fmt.Errorf("host %q is %w: run `host trust %s`", sess.Host, errHostNotPinned, sess.Host)
	}
	if hostPlacement.SSH == "" || hostPlacement.Bin == "" {
		return Placement{}, fmt.Errorf("host %q is %w: run `host provision %s`", sess.Host, errHostNotProvisioned, sess.Host)
	}
	if err := runner.CheckTarget(hostPlacement.SSH); err != nil {
		return Placement{}, fmt.Errorf("host %q: %w", sess.Host, err)
	}
	return hostPlacement, nil
}
