package fleet

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const noOperation = "true"

// ErrTimedOut reports a step on a host that did not answer in the time it had.
var ErrTimedOut = localized.NewSentinel(clitext.HostFaultTimedOut, "timed out")

type remoteStepError struct {
	step   string
	where  string
	reason string
	cause  error
}

func (e *remoteStepError) Error() string {
	return fmt.Sprintf("%s on %s: %s", e.step, e.where, e.reason)
}

func (e *remoteStepError) Unwrap() error { return e.cause }

type copyError struct {
	where  string
	reason string
	cause  error
}

func (e *copyError) Error() string {
	return fmt.Sprintf("copy herrscher to %s: %s", e.where, e.reason)
}

func (e *copyError) Unwrap() error { return e.cause }

// Capture runs argv on a host and returns what it printed.
func Capture(ctx context.Context, run Runner, argv ...string) (string, error) {
	command := run.Command(ctx, "", argv...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return "", &remoteStepError{step: argv[0], where: run.Describe(), reason: failureReason(&stderr, err), cause: stepCause(ctx)}
	}
	return stdout.String(), nil
}

func copyTo(ctx context.Context, run Runner, source, destination string) error {
	command := run.Copy(ctx, source, destination)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return &copyError{where: run.Describe(), reason: failureReason(&stderr, err), cause: ctx.Err()}
	}
	return nil
}

func failureReason(stderr *bytes.Buffer, err error) string {
	if said := strings.TrimSpace(stderr.String()); said != "" {
		return said
	}
	return err.Error()
}

func stepCause(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.Join(ctx.Err(), ErrTimedOut)
	}
	return ctx.Err()
}

// Answers reports whether host runs a command over the connection connect opens to it.
func Answers(ctx context.Context, connect Connector, host Host) bool {
	run, err := connect.Open(host)
	if err != nil {
		return false
	}
	return answer(ctx, run) == nil
}

func answer(ctx context.Context, run Runner) error {
	_, err := Capture(ctx, run, noOperation)
	return err
}

func together(tasks ...func()) {
	var running sync.WaitGroup
	for _, task := range tasks {
		running.Go(task)
	}
	running.Wait()
}
