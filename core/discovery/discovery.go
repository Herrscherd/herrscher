// Package discovery finds the machines a session could run on: herrscher daemons
// announcing themselves on the local network, online peers of the tailnet and the
// concrete ssh aliases of the user's configuration. Discovery reads and proposes;
// it never trusts a machine it finds and never writes a host: the operator adds
// the ones they choose.
package discovery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unicode"
)

// Route names the network path a candidate was found on.
type Route uint8

const (
	// RouteLAN is a daemon announced by DNS-SD on the local network.
	RouteLAN Route = iota + 1
	// RouteTailnet is a peer of the Tailscale network that is online.
	RouteTailnet
	// RouteSSH is a concrete host alias of the ssh configuration.
	RouteSSH
)

// String returns the lowercase name of the route, as the operator reads it.
func (r Route) String() string {
	switch r {
	case RouteLAN:
		return "lan"
	case RouteTailnet:
		return "tailnet"
	case RouteSSH:
		return "ssh"
	}
	return "unknown"
}

// MarshalText renders the route by its name, so that JSON output reads as words.
func (r Route) MarshalText() ([]byte, error) {
	return []byte(r.String()), nil
}

const fingerprintLength = 16

// ErrFingerprintInvalid reports a fingerprint that is not sixteen lowercase hex digits.
var ErrFingerprintInvalid = errors.New("fingerprint is not sixteen lowercase hex digits")

// Fingerprint is the short digest of a daemon's public key that identifies it.
// The zero value stands for a fingerprint that is not known.
type Fingerprint struct {
	digest string
}

// ParseFingerprint checks the text of a fingerprint and returns it as a value.
func ParseFingerprint(text string) (Fingerprint, error) {
	if !isLowerHex(text) {
		return Fingerprint{}, ErrFingerprintInvalid
	}
	return Fingerprint{digest: text}, nil
}

func isLowerHex(text string) bool {
	if len(text) != fingerprintLength {
		return false
	}
	for index := range len(text) {
		digit := text[index]
		if digit < '0' || digit > '9' && digit < 'a' || digit > 'f' {
			return false
		}
	}
	return true
}

// String returns the fingerprint, or the empty string when it is not known.
func (f Fingerprint) String() string {
	return f.digest
}

// IsZero reports whether the fingerprint is not known.
func (f Fingerprint) IsZero() bool {
	return f.digest == ""
}

// MarshalText renders the fingerprint as its text, empty when it is not known.
func (f Fingerprint) MarshalText() ([]byte, error) {
	return []byte(f.digest), nil
}

// Candidate is a machine that discovery proposes to the operator.
type Candidate struct {
	Name        string      `json:"name"`
	Address     string      `json:"address"`
	Route       Route       `json:"route"`
	Fingerprint Fingerprint `json:"fingerprint"`
	DaemonChain bool        `json:"daemon_chain"`
	SSHTarget   string      `json:"ssh_target,omitempty"`
}

// Source is one way of finding candidates, kept behind an interface so that the
// network and the files it reads can be replaced by fakes in tests. Find returns
// once its own bound elapses or ctx ends, whichever comes first, and leaves no
// goroutine running. The one exception is named in the godoc of the source that
// has it: a read blocked inside a system call cannot be interrupted, so its
// goroutine stays until the call returns while Find has already returned.
type Source interface {
	// Name is the short label of the source, shown when the source is unavailable.
	Name() string
	// Find returns the candidates the source sees, or an OverflowError with the
	// candidates it kept when it dropped some, or another error when it failed.
	Find(ctx context.Context) ([]Candidate, error)
}

// OverflowError reports that a source dropped candidates beyond its own limit. The
// candidates it kept are valid: Discover merges them and counts the dropped ones.
type OverflowError struct {
	Dropped int
}

// Error describes the overflow for logs; the operator reads the count instead.
func (e OverflowError) Error() string {
	return fmt.Sprintf("%d candidates dropped beyond the source limit", e.Dropped)
}

// Reason names why a source could not be read.
type Reason uint8

const (
	// ReasonFailed is a source that failed for a cause that is not named below.
	ReasonFailed Reason = iota + 1
	// ReasonDeadline is a source that did not answer before the deadline.
	ReasonDeadline
	// ReasonCanceled is a source whose discovery was interrupted by its caller.
	ReasonCanceled
	// ReasonRefused is a local socket that refused the connection, left by a stopped daemon.
	ReasonRefused
	// ReasonNotRegular is a path that is not a regular file, such as a named pipe.
	ReasonNotRegular
	// ReasonTooLarge is a file above the size the source reads.
	ReasonTooLarge
	// ReasonStatus is a daemon that answered its status request with a refusal.
	ReasonStatus
)

// String returns the lowercase name of the reason, as the operator reads it.
func (r Reason) String() string {
	switch r {
	case ReasonFailed:
		return "failed"
	case ReasonDeadline:
		return "deadline"
	case ReasonCanceled:
		return "canceled"
	case ReasonRefused:
		return "refused"
	case ReasonNotRegular:
		return "not_regular"
	case ReasonTooLarge:
		return "too_large"
	case ReasonStatus:
		return "status"
	}
	return "unknown"
}

// MarshalText renders the reason by its name, so that JSON output reads as words.
func (r Reason) MarshalText() ([]byte, error) {
	return []byte(r.String()), nil
}

// Unavailable is a source that could not be read, with the typed reason.
type Unavailable struct {
	Source string `json:"source"`
	Reason Reason `json:"reason"`
}

// Report is the outcome of one discovery: the candidates found, sorted, the sources
// that could not be read and why, and how many candidates were dropped beyond the
// limit of their source.
type Report struct {
	Candidates  []Candidate   `json:"candidates"`
	Unavailable []Unavailable `json:"unavailable,omitempty"`
	Dropped     int           `json:"dropped,omitempty"`
}

type sourceOutcome struct {
	name  string
	found []Candidate
	err   error
}

// Discover asks every source at once and merges what they return. A source that
// fails or stops answering when SourceDeadline ends is listed as unavailable, with
// the reason it failed, and does not stop the others. Every source receives that
// deadline as its context and returns once the context ends, except the one whose
// godoc names an exception: that source returns at the deadline too, and only its
// own goroutine outlives the call. Candidates
// that name the same route, the same machine and the same target are listed once;
// the same machine found on two routes stays twice, since each route leads to its
// own command.
func Discover(ctx context.Context, sources []Source) Report {
	ctx, cancel := context.WithTimeout(ctx, SourceDeadline)
	defer cancel()

	outcomes := make([]sourceOutcome, len(sources))
	var pending sync.WaitGroup
	for index, source := range sources {
		pending.Go(func() {
			found, err := source.Find(ctx)
			outcomes[index] = sourceOutcome{name: source.Name(), found: found, err: err}
		})
	}
	pending.Wait()

	report := Report{Candidates: []Candidate{}}
	for _, outcome := range outcomes {
		var overflow OverflowError
		if errors.As(outcome.err, &overflow) {
			report.Dropped += overflow.Dropped
		} else if outcome.err != nil {
			report.Unavailable = append(report.Unavailable, Unavailable{Source: outcome.name, Reason: reasonOf(outcome.err)})
			continue
		}
		for _, candidate := range outcome.found {
			candidate.Address = normalizeAddress(candidate.Address)
			report.Candidates = append(report.Candidates, candidate)
		}
	}
	slices.SortFunc(report.Candidates, compareCandidates)
	report.Candidates = slices.Compact(report.Candidates)
	return report
}

func reasonOf(err error) Reason {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return ReasonDeadline
	case errors.Is(err, context.Canceled):
		return ReasonCanceled
	case errors.Is(err, syscall.ECONNREFUSED):
		return ReasonRefused
	case errors.Is(err, ErrTailscaleStatus):
		return ReasonStatus
	case errors.Is(err, ErrSSHConfigNotRegular):
		return ReasonNotRegular
	case errors.Is(err, ErrSSHConfigTooLarge), errors.Is(err, ErrTailscaleTooLarge):
		return ReasonTooLarge
	}
	return ReasonFailed
}

func normalizeAddress(address string) string {
	return strings.ToLower(strings.TrimSuffix(address, "."))
}

func compareCandidates(left, right Candidate) int {
	return cmp.Or(
		cmp.Compare(left.Route, right.Route),
		cmp.Compare(left.Name, right.Name),
		cmp.Compare(left.Address, right.Address),
		cmp.Compare(left.Fingerprint.digest, right.Fingerprint.digest),
		cmp.Compare(left.SSHTarget, right.SSHTarget),
	)
}

func plainText(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) || unicode.In(char, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return char
	}, text)
}
