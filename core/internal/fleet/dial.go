package fleet

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrKeyPinMissing reports a host that has no confirmed key to check a connection against.
var ErrKeyPinMissing = localized.NewSentinel(clitext.HostFaultKeyPinMissing, "the host has no pinned key or no known_hosts file: run `host trust` again")

// Runner runs commands on one host and copies files to it.
type Runner interface {
	Command(ctx context.Context, dir string, argv ...string) *exec.Cmd
	Copy(ctx context.Context, src, dst string) *exec.Cmd
	Describe() string
}

// Dialer opens the connections to hosts, each checked against the key the operator confirmed.
type Dialer struct {
	Layout     runtimedir.Layout
	SSHVersion *runner.SSHVersion
	// Unshared is told when the connections to target cannot share one ssh session.
	Unshared func(target string, cause error)
}

// Open returns the runner of host: this machine when it has no ssh target.
func (d Dialer) Open(host Host) (Runner, error) {
	if host.SSH == "" {
		return runner.Local{}, nil
	}
	transport, err := d.SSH(host)
	if err != nil {
		return nil, err
	}
	return transport, nil
}

// SSH returns the ssh connection to host, pinned to its confirmed key.
func (d Dialer) SSH(host Host) (runner.SSH, error) {
	if err := runner.CheckTarget(host.SSH); err != nil {
		return runner.SSH{}, err
	}
	controlPath, err := runner.ControlPathFor(d.Layout, host.SSH)
	if err != nil {
		d.Unshared(host.SSH, err)
	}
	if host.HostKey == "" || host.KnownHosts == "" {
		return runner.SSH{}, fmt.Errorf("%w: host %q", ErrKeyPinMissing, host.Name)
	}
	return runner.SSH{Target: host.SSH, ControlPath: controlPath, Version: d.SSHVersion, KnownHosts: host.KnownHosts}, nil
}

// ScanKey reads the host key that target presents, before any trust in it.
func (d Dialer) ScanKey(ctx context.Context, target string) (runner.HostKey, error) {
	return runner.ScanHostKey(ctx, target, d.SSHVersion)
}
