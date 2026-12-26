package fleet

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/localized"
)

// StartLimit bounds a whole host start: the first answer asked, the start command, then the wait for the host to answer.
const StartLimit = reachLimit + roundLimit + startWaitLimit

var (
	// ErrNoStartCommand reports a start of a host that has no start command to run.
	ErrNoStartCommand = localized.NewSentinel(clitext.HostFaultStartNoCommand, "the host has no start command: set one with --start-command on host set")
	// ErrStartInProgress reports a start asked while the same host is already being started.
	ErrStartInProgress = localized.NewSentinel(clitext.HostFaultStartInProgress, "the host is already being started")
	// ErrAlreadyReachable reports a start of a host that already answers: nothing is launched.
	ErrAlreadyReachable = localized.NewSentinel(clitext.HostFaultAlreadyReachable, "the host already answers, nothing was started")
	// ErrStartFailed reports a start command that exited with an error.
	ErrStartFailed = localized.NewSentinel(clitext.HostFaultStartFailed, "the start command failed")
	// ErrStillSilent reports a started host that still does not answer in time.
	ErrStillSilent = localized.NewSentinel(clitext.HostFaultStillSilent, "the host still does not answer after the start command")
)

// Launcher runs a start command on the daemon machine and returns what it printed.
type Launcher func(ctx context.Context, argv []string) ([]byte, error)

func execLaunch(ctx context.Context, argv []string) ([]byte, error) {
	return exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput()
}

// Start runs the start command of the host called name, waits for the host to answer, and records when it started.
func (d *Desk) Start(ctx context.Context, name string) error {
	host, err := d.find(name)
	if err != nil {
		return err
	}
	if len(host.StartCommand) == 0 {
		return ErrNoStartCommand
	}
	release, claimed := d.claimStart(name)
	if !claimed {
		return ErrStartInProgress
	}
	defer release()
	if d.reachable(ctx, host) {
		return ErrAlreadyReachable
	}
	if err := d.runStart(ctx, host.StartCommand); err != nil {
		return err
	}
	if !d.waitForAnswer(ctx, host) {
		return ErrStillSilent
	}
	_, err = d.hosts.UpdateHost(name, func(current *Host) error {
		startedAt := d.now().UTC()
		current.StartAt = &startedAt
		return nil
	})
	return d.orNotFound(name, err)
}

func (d *Desk) claimStart(name string) (func(), bool) {
	d.startsMu.Lock()
	defer d.startsMu.Unlock()
	if d.starting[name] {
		return nil, false
	}
	d.starting[name] = true
	return func() {
		d.startsMu.Lock()
		defer d.startsMu.Unlock()
		delete(d.starting, name)
	}, true
}

func (d *Desk) reachable(ctx context.Context, host Host) bool {
	run, err := d.connect.Open(host)
	if err != nil {
		return false
	}
	var answered bool
	within(ctx, d.rounds.Reach, func(ctx context.Context) { answered = answer(ctx, run) == nil })
	return answered
}

func (d *Desk) waitForAnswer(ctx context.Context, host Host) bool {
	ctx, cancel := context.WithTimeout(ctx, d.rounds.Wait)
	defer cancel()
	for {
		if d.reachable(ctx, host) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d.rounds.Poll):
		}
	}
}

func (d *Desk) runStart(ctx context.Context, argv []string) error {
	ctx, cancel := context.WithTimeout(ctx, d.rounds.Launch)
	defer cancel()
	output, err := d.launch(ctx, argv)
	if err == nil {
		return nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrTimedOut
	}
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return fmt.Errorf("%w: exit code %d: %s", ErrStartFailed, exited.ExitCode(), redact.Output(output))
	}
	return err
}
