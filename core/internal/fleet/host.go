// Package fleet holds the machines a session can run on: their record, their settings and what is done to bring one in.
package fleet

import (
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// Local is the name of this machine. It is implicit: it always exists, it
// is never a stored record, and its workspace is the daemon's own.
const Local = "local"

var (
	// ErrUnknownFullPolicy reports a when-full setting that is neither wait nor refuse.
	ErrUnknownFullPolicy = localized.NewSentinel(clitext.HostFaultWhenFullInvalid, "when-full must be wait or refuse")
	// ErrUnknown reports an update to a host that is not registered.
	ErrUnknown = localized.NewSentinel(clitext.HostFaultUnknownHost, "no such host")
	// ErrReplaced reports a write decided for a host that was removed or replaced since the caller read it.
	ErrReplaced = localized.NewSentinel(clitext.HostFaultHostReplaced, "host was removed or replaced after it was read")
	// ErrExists reports an add of a host name that is already registered.
	ErrExists = localized.NewSentinel(clitext.HostFaultHostExists, "the host is already registered")
	// ErrFull reports a host whose live sessions and pending admissions fill its session limit.
	ErrFull = localized.NewSentinel(clitext.HostFaultHostFull, "the host is at its session limit")
)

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
	StartSeconds    *int       `json:"startseconds,omitempty"`
	StartCommand    []string   `json:"startcommand,omitempty"`
}

// Startable reports whether the host can be started: it is ephemeral, has a start command, and the last check saw it unreachable.
func (h *Host) Startable() bool {
	return h.Ephemeral && len(h.StartCommand) > 0 && h.Reachable != nil && !*h.Reachable
}
