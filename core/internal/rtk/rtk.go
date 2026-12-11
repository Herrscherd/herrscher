// Package rtk condenses agent Bash output through the rtk CLI, keeping the complete output on disk.
package rtk

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"time"
)

// Binary is the name rtk is installed under.
const Binary = "rtk"

const (
	versionFlag       = "--version"
	pipeSubcommand    = "pipe"
	pipeFilterFlag    = "-f"
	versionWait       = 2 * time.Second
	pipeWait          = 2 * time.Second
	pipeGrace         = time.Second
	maxPipeOutput     = 1 << 20
	userHookMarker    = "rtk hook"
	userRewriteMarker = "rtk-rewrite"
)

// LookPath resolves a binary name to a path, as exec.LookPath does.
type LookPath func(file string) (string, error)

// Status is what the probe finds: whether rtk is on the PATH, its version, and whether the operator's own hook already runs rtk.
type Status struct {
	Present  bool
	Version  string
	UserHook bool
}

// Probe reports rtk's state, reading the settings files that govern the operator's home for an rtk hook that already runs it.
func Probe(ctx context.Context, look LookPath, home string) Status {
	status := Status{UserHook: HasUserHook("", home)}
	path, err := look(Binary)
	if err != nil {
		return status
	}
	status.Present = true
	status.Version = version(ctx, path)
	return status
}

func version(ctx context.Context, path string) string {
	bounded, cancel := context.WithTimeout(ctx, versionWait)
	defer cancel()
	out, err := exec.CommandContext(bounded, path, versionFlag).Output()
	if err != nil {
		return ""
	}
	return ParseVersion(string(out))
}

// ParseVersion reads the version out of the line `rtk --version` prints, empty when it names none.
func ParseVersion(out string) string {
	fields := strings.Fields(out)
	if len(fields) == 2 && fields[0] == Binary {
		return fields[1]
	}
	return ""
}

// Pipe filters input through `rtk pipe -f filter` and returns the filtered bytes, false when rtk does not answer within pipeWait, answers more than maxPipeOutput bytes, or fails. On Unix rtk runs in its own process group, killed as a whole when the wait expires. On Windows its processes are put in a job object right after start, and a process created by rtk before that assignment is outside the job; rtk pipe does not fork, so that window is theoretical, and the job is terminated when the wait expires and again when the call returns. A process started by rtk before the job assignment may survive on Windows.
func Pipe(ctx context.Context, binary, filter string, input io.Reader) ([]byte, bool) {
	bounded, cancel := context.WithTimeout(ctx, pipeWait)
	defer cancel()
	stdout := &cappedOutput{limit: maxPipeOutput, stop: cancel}
	cmd := exec.CommandContext(bounded, binary, pipeSubcommand, pipeFilterFlag, filter)
	cmd.Stdin = input
	cmd.Stdout = stdout
	cmd.WaitDelay = pipeGrace
	group, err := newProcessGroup(cmd)
	if err != nil {
		slog.Debug("rtk pipe could not be grouped, the output is kept as written", "filter", filter, "err", err)
		return nil, false
	}
	if err := runGrouped(cmd, group); err != nil {
		slog.Debug("rtk pipe did not filter, the output is kept as written", "filter", filter, "err", err)
		return nil, false
	}
	if stdout.overflowed {
		slog.Debug("rtk pipe output over the cap, the output is kept as written", "filter", filter)
		return nil, false
	}
	return stdout.buf.Bytes(), true
}

func runGrouped(cmd *exec.Cmd, group *processGroup) error {
	if err := cmd.Start(); err != nil {
		return errors.Join(err, group.release())
	}
	if err := group.adopt(cmd.Process); err != nil {
		return errors.Join(err, cmd.Process.Kill(), cmd.Wait(), group.release())
	}
	return errors.Join(cmd.Wait(), group.release())
}

type cappedOutput struct {
	buf        bytes.Buffer
	limit      int
	stop       context.CancelFunc
	overflowed bool
}

var errOutputTooLarge = errors.New("rtk output over the cap")

func (c *cappedOutput) Write(chunk []byte) (int, error) {
	if c.buf.Len()+len(chunk) > c.limit {
		c.overflowed = true
		c.stop()
		return 0, errOutputTooLarge
	}
	return c.buf.Write(chunk)
}
