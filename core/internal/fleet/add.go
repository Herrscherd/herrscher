package fleet

import (
	"context"
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

// Step is one stage of adding a host.
type Step string

// The stages of adding a host, in the order they run.
const (
	StepValidate   Step = "validate"
	StepReach      Step = "reach"
	StepKey        Step = "key"
	StepKnownHosts Step = "known-hosts"
	StepProvision  Step = "provision"
	StepRegister   Step = "register"
)

// Candidate is a machine to register as a host. An empty Key only reads the key the machine presents.
type Candidate struct {
	Name      string
	SSH       string
	Workspace string
	Key       string
	Settings  Change
}

// Added is what adding a host reached: the key the machine presents, and the host once it is registered.
type Added struct {
	Host       Host
	Key        runner.HostKey
	Registered bool
}

// UncleanError reports a failed add that also left something behind.
type UncleanError struct {
	Cause   error
	Cleanup error
}

func (e *UncleanError) Error() string { return e.Cause.Error() + ": " + e.Cleanup.Error() }

func (e *UncleanError) Unwrap() error { return e.Cause }

// Add registers candidate: it confirms the key the machine presents, brings the binary there and keeps the record.
// It tells passed each stage it finishes, and returns what it reached even when it fails.
func (d *Desk) Add(ctx context.Context, candidate *Candidate, passed func(Step)) (Added, error) {
	host := Host{Name: candidate.Name, SSH: candidate.SSH, Workspace: candidate.Workspace}
	if err := d.checkNew(host); err != nil {
		return Added{}, err
	}
	if candidate.Settings.Projects == nil {
		return Added{}, ErrProjectsRequired
	}
	if err := candidate.Settings.Apply(&host); err != nil {
		return Added{}, err
	}
	passed(StepValidate)
	key, err := d.connect.ScanKey(ctx, host.SSH)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Added{}, ctxErr
		}
		return Added{}, err
	}
	passed(StepReach)
	if strengthErr := runner.CheckHostKeyStrength(ctx, key); strengthErr != nil {
		return Added{}, strengthErr
	}
	if candidate.Key != "" {
		if givenErr := checkGivenKey(candidate.Key, key); givenErr != nil {
			return Added{Key: key}, givenErr
		}
	}
	passed(StepKey)
	if candidate.Key == "" {
		return Added{Key: key}, nil
	}
	registered, err := d.bringIn(ctx, host, key, passed)
	if err != nil {
		return Added{Key: key}, err
	}
	return Added{Host: registered, Key: key, Registered: true}, nil
}

func (d *Desk) checkNew(host Host) error {
	switch {
	case host.Name == "":
		return ErrNameMissing
	case host.Name == Local:
		return ErrLocalReserved
	case host.SSH == "":
		return &TargetMissingError{Name: host.Name}
	case strings.HasPrefix(host.SSH, "-"):
		return ErrTargetDash
	case !strings.HasPrefix(host.Workspace, "/"):
		return &WorkspaceError{Name: host.Name, Workspace: host.Workspace}
	}
	if _, exists := d.hosts.FindHost(host.Name); exists {
		return &ExistsError{Name: host.Name}
	}
	return nil
}

func (d *Desk) bringIn(ctx context.Context, host Host, key runner.HostKey, passed func(Step)) (Host, error) {
	knownHosts := d.hosts.KnownHostsFile(host.Name)
	pin, err := runner.StagePinHostKey(knownHosts, key)
	if err != nil {
		return Host{}, &KeyStoreError{Path: knownHosts, Cause: err}
	}
	passed(StepKnownHosts)
	host.HostKey, host.KnownHosts = key.Fingerprint, pin.Path()
	provisioned, err := d.provision(ctx, host)
	if err != nil {
		return Host{}, unclean(err, pin.Abort())
	}
	passed(StepProvision)
	provisioned.KnownHosts = knownHosts
	if err := d.register(provisioned, pin); err != nil {
		return Host{}, err
	}
	passed(StepRegister)
	return provisioned, nil
}

func (d *Desk) register(host Host, pin *atomicfile.Staged) error {
	if err := d.hosts.AddHost(host); err != nil {
		if errors.Is(err, ErrExists) {
			err = &ExistsError{Name: host.Name}
		}
		return unclean(err, pin.Abort())
	}
	if err := pin.Commit(); err != nil {
		_, removeErr := d.hosts.RemoveHost(host.Name)
		return unclean(err, removeErr)
	}
	return nil
}

func unclean(cause, cleanup error) error {
	if cleanup == nil {
		return cause
	}
	return &UncleanError{Cause: cause, Cleanup: cleanup}
}
