package state

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"
)

// LocalHost is the name of this machine. It is implicit: it always exists, it
// is never a stored record, and its workspace is the daemon's own.
const LocalHost = "local"

// ErrUnknownFullPolicy reports a when-full setting that is neither wait nor refuse.
var ErrUnknownFullPolicy = errors.New("when-full must be wait or refuse")

// ErrUnknownHost reports an update to a host that is not registered.
var ErrUnknownHost = errors.New("no such host")

// ErrHostReplaced reports a write decided for a host that was removed or replaced since the caller read it.
var ErrHostReplaced = errors.New("host was removed or replaced after it was read")

// ErrHostExists reports an add of a host name that is already registered.
var ErrHostExists = errors.New("the host is already registered")

// ErrHostFull reports a host whose live sessions and pending admissions fill its session limit.
var ErrHostFull = errors.New("the host is at its session limit")

// FullPolicy says what a new session does when its host is full or unreachable.
type FullPolicy string

const (
	// FullRefuse fails the session at once. It is the default: a host that is full
	// is not a reason to queue sessions without the operator asking for it.
	FullRefuse FullPolicy = "refuse"
	// FullWait holds the session until a slot frees on the host or the wait limit passes.
	FullWait FullPolicy = "wait"
)

// ParseFullPolicy reads a when-full setting. An empty value is the default.
func ParseFullPolicy(text string) (FullPolicy, error) {
	switch FullPolicy(text) {
	case "", FullRefuse:
		return FullRefuse, nil
	case FullWait:
		return FullWait, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnknownFullPolicy, text)
	}
}

// Host is a named place where a session's process runs.
type Host struct {
	Name      string `json:"name"`
	SSH       string `json:"ssh,omitempty"`
	Workspace string `json:"workspace,omitempty"`
	Bin       string `json:"bin,omitempty"`
	Version   string `json:"version,omitempty"`
	GOOS      string `json:"goos,omitempty"`
	GOARCH    string `json:"goarch,omitempty"`
	// HostKey is the SHA256 fingerprint of the ssh host key the operator confirmed.
	HostKey string `json:"hostkey,omitempty"`
	// KnownHosts is the dedicated known_hosts file that pins HostKey for every connection to this host.
	KnownHosts string `json:"knownhosts,omitempty"`
	// KeyChanged holds the fingerprint a check saw in place of HostKey. While set, the host takes no new session.
	KeyChanged string `json:"keychanged,omitempty"`
	// BinSHA256 is the digest of the herrscher binary provisioned on the host, checked at every launch.
	BinSHA256 string `json:"binsha256,omitempty"`
	// Projects lists the projects a session may use on this host, unless AllProjects is set.
	Projects    []string `json:"projects,omitempty"`
	AllProjects bool     `json:"allprojects,omitempty"`
	// MaxSessions caps the sessions running on this host at once. Zero means no cap.
	MaxSessions int        `json:"maxsessions,omitempty"`
	WhenFull    FullPolicy `json:"whenfull,omitempty"`
	// Load is the 1-minute load average the last check read, and LoadAt when.
	Load            *float64   `json:"load,omitempty"`
	LoadAt          *time.Time `json:"loadat,omitempty"`
	Cores           int        `json:"cores,omitempty"`
	MemoryBytes     uint64     `json:"memorybytes,omitempty"`
	ResourcesAt     *time.Time `json:"resourcesat,omitempty"`
	MemoryUsedBytes *uint64    `json:"memoryusedbytes,omitempty"`
	Reachable       *bool      `json:"reachable,omitempty"`
	ReachableAt     *time.Time `json:"reachableat,omitempty"`
	Ephemeral       bool       `json:"ephemeral,omitempty"`
	HourlyPrice     *Price     `json:"hourlyprice,omitempty"`
	StartAt         *time.Time `json:"startat,omitempty"`
}

// KnownHostsFile names the dedicated known_hosts file of host name, beside the state file.
func (s *State) KnownHostsFile(name string) string {
	return filepath.Join(filepath.Dir(s.path), "known_hosts", knownHostsStem(name)+".known_hosts")
}

// SnapshotHosts returns a copy of the registered hosts. A copy, not the slice:
// callers iterate it outside the mutex.
func (s *State) SnapshotHosts() []Host {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Host(nil), s.Hosts...)
}

// FindHost returns the record named name. LocalHost is never one: it needs no
// record, and giving it one would let an operator redefine what "here" means.
func (s *State) FindHost(name string) (Host, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Hosts {
		if s.Hosts[idx].Name == name {
			return s.Hosts[idx], true
		}
	}
	return Host{}, false
}

// AddHost registers a new host. It refuses a name that is already taken, so two adds cannot overwrite each other.
func (s *State) AddHost(host Host) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Hosts {
		if s.Hosts[idx].Name == host.Name {
			return fmt.Errorf("%w: %q", ErrHostExists, host.Name)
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
func (s *State) UpdateHost(name string, change func(*Host) error) (Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updateHostLocked(name, change)
}

// UpdateHostAt applies change as [State.UpdateHost] does, but only while name is still the host generation names.
func (s *State) UpdateHostAt(name string, generation uint64, change func(*Host) error) (Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token, present := s.hostTokens[name]; !present || token != generation {
		return Host{}, ErrHostReplaced
	}
	return s.updateHostLocked(name, change)
}

func (s *State) updateHostLocked(name string, change func(*Host) error) (Host, error) {
	for idx := range s.Hosts {
		if s.Hosts[idx].Name != name {
			continue
		}
		updated := s.Hosts[idx]
		if err := change(&updated); err != nil {
			return Host{}, err
		}
		return updated, setAndSaveLocked(s, &s.Hosts[idx], updated)
	}
	return Host{}, fmt.Errorf("%w: %q", ErrUnknownHost, name)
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
