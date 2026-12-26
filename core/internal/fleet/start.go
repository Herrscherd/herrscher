package fleet

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/boundedbuf"
)

const (
	startLaunchLimit = 2 * time.Minute
	startWaitDelay   = 2 * time.Second
	launchOutputCap  = 16 << 10
)

// StartLimit bounds a whole host start: the first answer asked, the start command, then the wait for the host to answer.
const StartLimit = reachLimit + startLaunchLimit + startWaitLimit

var (
	// ErrNoStartCommand reports a start of a host that has no start command to run.
	ErrNoStartCommand = localized.NewSentinel(clitext.HostFaultStartNoCommand, "the host has no start command: set one with --start-command on host set")
	// ErrStartInProgress reports a start asked while the same host is already being started.
	ErrStartInProgress = localized.NewSentinel(clitext.HostFaultStartInProgress, "the host is already being started")
	// ErrAlreadyReachable reports a start of a host that already answers: nothing is launched.
	ErrAlreadyReachable = localized.NewSentinel(clitext.HostFaultAlreadyReachable, "the host already answers, nothing was started")
	// ErrStillSilent reports a started host that still does not answer in time.
	ErrStillSilent = localized.NewSentinel(clitext.HostFaultStillSilent, "the host still does not answer after the start command")
)

// StartError reports a start command that failed: it exited with Code and Output, or, when Exited is false, it did not run at all.
type StartError struct {
	Program string
	Exited  bool
	Code    int
	Output  string
	cause   error
}

func (e *StartError) Error() string {
	if e.Exited {
		return fmt.Sprintf("start command %s exited with code %d: %s", e.Program, e.Code, e.Output)
	}
	return fmt.Sprintf("start command %s does not start: %v", e.Program, e.cause)
}

func (e *StartError) Unwrap() error {
	return e.cause
}

// Launcher runs a start command on the daemon machine and returns what it printed.
type Launcher func(ctx context.Context, argv []string) ([]byte, error)

func execLaunch(ctx context.Context, argv []string) ([]byte, error) {
	out := boundedbuf.New(launchOutputCap)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = startWaitDelay
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return []byte(out.String()), err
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
		return cmp.Or(d.recordAnswer(name, false, 0), error(ErrAlreadyReachable))
	}
	began := d.now()
	if failure := d.runStart(ctx, host.StartCommand); failure != nil {
		return failure
	}
	if !d.waitForAnswer(ctx, host) {
		return ErrStillSilent
	}
	return d.recordAnswer(name, true, d.now().Sub(began))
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

func (d *Desk) recordAnswer(name string, started bool, took time.Duration) error {
	now := d.now().UTC()
	_, err := d.hosts.UpdateHost(name, func(current *Host) error {
		answers := true
		current.Reachable = &answers
		current.ReachableAt = &now
		if started {
			current.StartAt = &now
			seconds := int(took.Round(time.Second).Seconds())
			current.StartSeconds = &seconds
		}
		return nil
	})
	return d.orNotFound(name, err)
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
	failure := &StartError{Program: argv[0], Output: strings.TrimSpace(redact.Output(output)), cause: err}
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		failure.Exited, failure.Code = true, exited.ExitCode()
	}
	return failure
}
