// Package shell runs one command in the folder of a session, once the approval policy of that session
// allows it.
package shell

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/boundedbuf"
)

// Timeout is how long a command may run.
const Timeout = 2 * time.Minute

const (
	pipeGrace = 2 * time.Second
	outputCap = 16 << 10
)

var (
	// ErrRefused reports a command the approval policy did not allow.
	ErrRefused = localized.NewSentinel(clitext.HostFaultShellRefused, "command refused")
	// ErrEmpty reports a command without text.
	ErrEmpty = localized.NewSentinel(clitext.HostFaultEmptyShellCommand, "session shell: the command is empty")
	// ErrUnknownSession reports a session nobody opened.
	ErrUnknownSession = localized.NewSentinel(clitext.HostFaultUnknownShellSession, "session shell: unknown session")
	// ErrRemote reports a session that runs on another machine, where this one runs no command.
	ErrRemote = localized.NewSentinel(clitext.HostFaultRemoteShellSession, "session shell: remote session, command refused")
)

// Place is where a session runs.
type Place struct {
	Dir    string
	Remote bool
}

// Needs is what a shell asks of its host. Approve asks the policy of the session, and tells why it
// refuses.
type Needs struct {
	Find    func(session string) (Place, bool)
	Approve func(ctx context.Context, session, command string) (allowed bool, reason string)
}

// Shell runs commands in the folders of the sessions.
type Shell struct {
	needs Needs
}

// Outcome is what a command left once it ended. Output holds what it wrote on both streams, up to a
// limit that Truncated reports.
type Outcome struct {
	Output    string
	Truncated bool
	ExitCode  int
}

// New returns a shell that has run nothing yet.
func New(needs Needs) *Shell {
	return &Shell{needs: needs}
}

// Run runs a command in the folder of a session. A command that ends on a failure is an outcome, not an
// error.
func (s *Shell) Run(ctx context.Context, session, command string) (Outcome, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return Outcome{}, ErrEmpty
	}
	place, found := s.needs.Find(session)
	if !found {
		return Outcome{}, fmt.Errorf("%w %q", ErrUnknownSession, session)
	}
	if place.Remote {
		return Outcome{}, fmt.Errorf("%w %q", ErrRemote, session)
	}
	if allowed, reason := s.needs.Approve(ctx, session, command); !allowed {
		return Outcome{}, fmt.Errorf("%w: %s", ErrRefused, reason)
	}
	return runIn(ctx, place.Dir, command)
}

func runIn(ctx context.Context, dir, command string) (Outcome, error) {
	limited, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	written := boundedbuf.New(outputCap)
	cmd := exec.CommandContext(limited, "sh", "-c", command)
	cmd.Env = gitenv.Environ()
	cmd.Dir = dir
	cmd.Stdout = written
	cmd.Stderr = written
	cmd.WaitDelay = pipeGrace
	err := cmd.Run()
	outcome := Outcome{Output: written.String(), Truncated: written.Truncated()}
	if exit, failed := errors.AsType[*exec.ExitError](err); failed {
		outcome.ExitCode = exit.ExitCode()
		return outcome, nil
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		return outcome, nil
	}
	return outcome, err
}
