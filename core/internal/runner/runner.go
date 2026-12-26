// Package runner decides where a command runs: here, or on another machine.
// It is the only place in core that knows ssh exists.
package runner

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

// Runner builds the command that runs argv with dir as its working directory,
// here or on another machine.
type Runner interface {
	Command(ctx context.Context, dir string, argv ...string) *exec.Cmd
	// Describe names where commands land, for error messages.
	Describe() string
}

// Forward is one unix socket of this machine, exposed at Remote on the other.
// It is how a remote process reaches the daemon without a new transport: the
// control connection is already a net.Conn carrying JSON lines.
type Forward struct {
	Remote string
	Local  string
}

// Local runs commands on this machine, which is what herrscher has always done.
type Local struct{}

// Command builds the command that runs argv in dir, bound to ctx.
func (Local) Command(ctx context.Context, dir string, argv ...string) *exec.Cmd {
	var cmd *exec.Cmd
	if argv[0] == "git" {
		cmd = gitenv.CommandIn(ctx, dir, argv[1:]...)
	} else {
		cmd = exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Env = gitenv.Environ()
	}
	cmd.Dir = dir
	return cmd
}

// Describe names the local runner for logs and status.
func (Local) Describe() string { return "local" }

// Copy puts src at dst. Local has no host to reach, so this is a plain copy; it
// exists so provisioning can be written against one interface.
func (Local) Copy(ctx context.Context, src, dst string) *exec.Cmd {
	return exec.CommandContext(ctx, "cp", "-f", src, dst)
}

// GitSSHCommand is the ssh git runs to reach a remote when it must neither prompt nor wait long for the host.
const GitSSHCommand = "ssh -o BatchMode=yes -o ConnectTimeout=10"

// SSH runs commands on Target. It carries no state of its own: one value can be
// built per launch, from a host record.
type SSH struct {
	Target      string
	ControlPath string
	KnownHosts  string
	Forwards    []Forward
	Version     *SSHVersion
	longLived   bool
}

// Describe names the SSH runner for logs and status.
func (s SSH) Describe() string { return s.Target }

// OwnConnection returns a copy that opens its own ssh connection instead of joining the
// multiplexed one, so the forwards it requests end with that connection.
func (s SSH) OwnConnection() SSH {
	s.ControlPath = ""
	s.longLived = true
	return s
}

func (s SSH) options(ctx context.Context) ([]string, error) {
	algorithms, err := s.Version.algorithmOptions(ctx)
	if err != nil {
		return nil, err
	}
	opts := []string{"-o", batchModeOption, "-o", "ExitOnForwardFailure=yes", "-o", "ConnectTimeout=10"}
	if !s.longLived {
		opts = append(opts, "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3")
	}
	opts = append(opts, noAgentOrX11()...)
	opts = append(opts, algorithms...)
	opts = append(opts, s.hostKeyPolicy(ctx)...)
	return append(opts, s.multiplex()...), nil
}

const batchModeOption = "BatchMode=yes"

func noAgentOrX11() []string {
	return []string{"-o", "ForwardAgent=no", "-o", "ForwardX11=no"}
}

func (s SSH) hostKeyPolicy(ctx context.Context) []string {
	policy := s.Version.knownHostsCommandOff(ctx)
	if s.KnownHosts == "" {
		return policy
	}
	return append(
		policy,
		"-o", "StrictHostKeyChecking=yes",
		"-o", "UserKnownHostsFile=\""+s.KnownHosts+"\"",
		"-o", "GlobalKnownHostsFile="+os.DevNull,
	)
}

func (s SSH) multiplex() []string {
	if s.ControlPath == "" {
		return []string{"-o", "ControlMaster=no", "-o", "ControlPath=none"}
	}
	return []string{
		"-o", "ControlMaster=auto",
		"-o", "ControlPath=" + s.ControlPath,
		"-o", "ControlPersist=60s",
	}
}

// Command builds the SSH command that runs argv in dir, bound to ctx.
func (s SSH) Command(ctx context.Context, dir string, argv ...string) *exec.Cmd {
	args, err := s.options(ctx)
	if err != nil {
		return refused(ctx, err)
	}
	for _, f := range s.Forwards {
		args = append(args, "-R", f.Remote+":"+f.Local)
	}
	return s.command(ctx, "ssh", append(args, "--", s.Target, script(dir, argv))...)
}

// Terminal builds the ssh command that runs argv on a terminal of the target, for a person to answer it. It opens its own connection and carries no forward.
func (s SSH) Terminal(ctx context.Context, argv ...string) *exec.Cmd {
	alone := SSH{Target: s.Target, KnownHosts: s.KnownHosts, Version: s.Version}
	args, err := alone.options(ctx)
	if err != nil {
		return refused(ctx, err)
	}
	return alone.command(ctx, "ssh", append(args, "-t", "--", alone.Target, script("", argv))...)
}

func (s SSH) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	if err := CheckTarget(s.Target); err != nil {
		cmd.Err = err
	}
	return cmd
}

func refused(ctx context.Context, err error) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "ssh")
	cmd.Err = err
	return cmd
}

// ClearForwards returns the command that removes the far end of every forward
// and names the ones that were still there, or nil when there is nothing to
// forward. It runs before a launch, to clear a socket left by a crash, and
// after a run, to clear the ones the run's ssh could not remove itself. It
// carries no forward of its own: it would fail on the socket it exists to
// remove.
func (s SSH) ClearForwards(ctx context.Context) *exec.Cmd {
	if len(s.Forwards) == 0 {
		return nil
	}
	argv := []string{"sh", "-c", clearSocketsScript, "sh"}
	for _, f := range s.Forwards {
		argv = append(argv, f.Remote)
	}
	bare := SSH{Target: s.Target, ControlPath: s.ControlPath, KnownHosts: s.KnownHosts, Version: s.Version}
	args, err := bare.options(ctx)
	if err != nil {
		return refused(ctx, err)
	}
	return s.command(ctx, "ssh", append(args, "--", bare.Target, script("", argv))...)
}

const clearSocketsScript = `for f; do if [ -e "$f" ]; then printf '%s\n' "$f"; fi; rm -f "$f"; done`

// Copy puts a local file at dst on the target, over the same multiplexed
// connection the commands use.
func (s SSH) Copy(ctx context.Context, src, dst string) *exec.Cmd {
	algorithms, err := s.Version.algorithmOptions(ctx)
	if err != nil {
		return refused(ctx, err)
	}
	args := append([]string{"-o", batchModeOption}, noAgentOrX11()...)
	args = append(args, algorithms...)
	args = append(args, s.hostKeyPolicy(ctx)...)
	args = append(args, s.multiplex()...)
	portArgs, endpoint, err := scpEndpoint(s.Target)
	if err != nil {
		return refused(ctx, err)
	}
	args = append(args, portArgs...)
	return s.command(ctx, "scp", append(args, "--", src, endpoint+":"+dst)...)
}

func scpEndpoint(target string) ([]string, string, error) {
	if !strings.HasPrefix(target, "ssh://") {
		return nil, target, nil
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return nil, "", fmt.Errorf("ssh target %q: %w", target, err)
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, "", ErrEmptyTarget
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if parsed.User != nil {
		host = parsed.User.Username() + "@" + host
	}
	if port := parsed.Port(); port != "" {
		return []string{"-P", port}, host, nil
	}
	return nil, host, nil
}

func script(dir string, argv []string) string {
	if dir == "" {
		return "exec " + shellquote.Join(argv)
	}
	return "cd " + shellquote.Quote(dir) + " && exec " + shellquote.Join(argv)
}

// ErrTargetDash reports an ssh target that would be read as an option.
var ErrTargetDash = errors.New("ssh target starts with a dash")

// ErrEmptyTarget reports an ssh target that names no host.
var ErrEmptyTarget = errors.New("ssh target is empty")

// CheckTarget rejects a target that names no host or that ssh would read as one of its own options.
func CheckTarget(target string) error {
	if target == "" {
		return ErrEmptyTarget
	}
	if strings.HasPrefix(target, "-") {
		return fmt.Errorf("%w: %q", ErrTargetDash, target)
	}
	return nil
}
