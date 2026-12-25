package fleet

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrKeyChanged reports a host that presents another key than the confirmed one.
	ErrKeyChanged = localized.NewSentinel(clitext.HostFaultKeyChanged, "the host key changed since it was confirmed: the host takes no session until its new key is trusted")
	// ErrWaitLimit reports a host that stayed full for as long as a session may wait.
	ErrWaitLimit = localized.NewSentinel(clitext.HostFaultWaitLimit, "the host stayed full past the wait limit")
	// ErrUnreachable reports a host that ssh cannot reach.
	ErrUnreachable = localized.NewSentinel(clitext.HostFaultUnreachable, "the host cannot be reached over ssh")
	// ErrProjectNotAllowed reports a project that is not on the list of the host.
	ErrProjectNotAllowed = localized.NewSentinel(clitext.HostFaultProjectDenied, "the project is not on the allowed list of the host")
	// ErrProjectMissing reports a session without a project on a host that only runs the projects on its list.
	ErrProjectMissing = localized.NewSentinel(clitext.HostFaultProjectMissing, "the session names no project, and the host runs only the projects on its list")
)

// NotProvisionedError reports a host that has no herrscher binary yet.
type NotProvisionedError struct {
	Name string
}

func (e *NotProvisionedError) Error() string {
	return fmt.Sprintf("host %q is not provisioned: run `host provision %s`", e.Name, e.Name)
}

// VersionMismatchError reports a host that runs another build than the one this daemon builds.
type VersionMismatchError struct {
	Name string
	Have string
	Want string
}

func (e *VersionMismatchError) Error() string {
	return fmt.Sprintf("host %q runs herrscher %s but this daemon builds %s: run `host provision %s`", e.Name, e.Have, e.Want, e.Name)
}

// Roster lists the registered hosts and counts the places taken on each.
type Roster interface {
	SnapshotHosts() []Host
	FindHost(name string) (Host, bool)
	HostTaken(name string) int
}

// Reserve takes a place on host, or refuses with ErrFull.
type Reserve func(host Host) error

// PlacementNeeds is what a placement works with.
type PlacementNeeds struct {
	Hosts   Roster
	Connect func(host Host) (runner.SSH, error)
	// Verify refuses a binary that is not the one recorded for the host.
	Verify func(ctx context.Context, transport runner.SSH, bin, digest string) error
	// Version is the build that hosts must run, empty when it is unknown.
	Version func() string
	// LocalCopy is where this machine keeps the repository that a host has at repo.
	LocalCopy func(repo string) string
	// WaitLimit bounds the wait for a place on a full host, Poll is the time between two attempts.
	WaitLimit time.Duration
	Poll      time.Duration
}

// Placement decides whether a host takes a session.
type Placement struct {
	needs PlacementNeeds
	queue *queue
}

// NewPlacement returns the placement that works with needs.
func NewPlacement(needs PlacementNeeds) *Placement {
	return &Placement{needs: needs, queue: newQueue()}
}

// Reach returns the host called name with the connection to it. It refuses a host that is not registered or not provisioned.
func (p *Placement) Reach(name string) (Host, runner.SSH, error) {
	host, ok := p.needs.Hosts.FindHost(name)
	if !ok {
		return Host{}, runner.SSH{}, NotRegistered(p.needs.Hosts.SnapshotHosts(), name)
	}
	if host.Bin == "" {
		return Host{}, runner.SSH{}, &NotProvisionedError{Name: name}
	}
	transport, err := p.needs.Connect(host)
	if err != nil {
		return Host{}, runner.SSH{}, err
	}
	return host, transport, nil
}

// CheckProject refuses a project that the host called name does not run, without contacting it.
func (p *Placement) CheckProject(name, project string) error {
	host, ok := p.needs.Hosts.FindHost(name)
	if !ok {
		return NotRegistered(p.needs.Hosts.SnapshotHosts(), name)
	}
	return host.CheckProject(project)
}

// CheckProject refuses a project that the host does not run.
func (h *Host) CheckProject(project string) error {
	if h.AllProjects {
		return nil
	}
	if project == "" {
		return fmt.Errorf("%w: host %q", ErrProjectMissing, h.Name)
	}
	if !slices.Contains(h.Projects, project) {
		return fmt.Errorf("%w: %q on host %q", ErrProjectNotAllowed, project, h.Name)
	}
	return nil
}

// Admit takes a place on the host called name, or refuses at once.
func (p *Placement) Admit(ctx context.Context, name string, reserve Reserve) error {
	host, transport, err := p.Reach(name)
	if err != nil {
		return err
	}
	if host.KeyChanged != "" {
		return fmt.Errorf("%w: host %q, pinned %s, now %s", ErrKeyChanged, name, host.HostKey, host.KeyChanged)
	}
	if err := p.verify(ctx, &host, transport); err != nil {
		return err
	}
	if want := p.needs.Version(); want != "" && host.Version != want {
		return &VersionMismatchError{Name: name, Have: host.Version, Want: want}
	}
	if err := reserve(host); err != nil {
		if errors.Is(err, ErrFull) {
			return fmt.Errorf("%w: host %q holds its %d sessions", ErrFull, name, host.MaxSessions)
		}
		return err
	}
	return nil
}

func (p *Placement) verify(ctx context.Context, host *Host, transport runner.SSH) error {
	err := p.needs.Verify(ctx, transport, host.Bin, host.BinSHA256)
	if err == nil || !runner.IsTransportFailure(err) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrUnreachable, err)
}

// AdmitOrWait takes a place on the host called name. A host set to wait when it is full makes the session wait for its turn.
func (p *Placement) AdmitOrWait(ctx context.Context, name string, reserve Reserve) error {
	host, _ := p.needs.Hosts.FindHost(name)
	if host.WhenFull != FullWait {
		return p.Admit(ctx, name, reserve)
	}
	return p.awaitRoom(ctx, name, reserve)
}

func (p *Placement) awaitRoom(ctx context.Context, name string, reserve Reserve) error {
	ticket := p.queue.join(name)
	defer p.queue.leave(name, ticket)
	limit := time.NewTimer(p.needs.WaitLimit)
	defer limit.Stop()
	poll := time.NewTicker(p.needs.Poll)
	defer poll.Stop()
	var last error
	for {
		if p.queue.isNext(name, ticket) {
			err := p.admitWithin(ctx, name, reserve)
			if err == nil || !retryable(err) {
				return err
			}
			last = err
		}
		select {
		case <-ctx.Done():
			return withLastAttempt(ctx.Err(), last)
		case <-limit.C:
			return withLastAttempt(ErrWaitLimit, last)
		case <-poll.C:
		}
	}
}

func (p *Placement) admitWithin(ctx context.Context, name string, reserve Reserve) error {
	admitCtx, cancel := context.WithTimeout(ctx, p.needs.WaitLimit)
	defer cancel()
	err := p.Admit(admitCtx, name, reserve)
	if err != nil && ctx.Err() == nil && admitCtx.Err() != nil {
		return ErrWaitLimit
	}
	return err
}

func withLastAttempt(cause, last error) error {
	if last == nil {
		return cause
	}
	return fmt.Errorf("%w: %w", cause, last)
}

func retryable(err error) bool {
	return errors.Is(err, ErrFull) || errors.Is(err, ErrUnreachable)
}
