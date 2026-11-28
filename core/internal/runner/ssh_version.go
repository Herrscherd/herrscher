package runner

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
)

const (
	knownHostsCommandMajor = 8
	knownHostsCommandMinor = 5
	sshTransportExit       = 255
)

var sshVersionPattern = regexp.MustCompile(`OpenSSH[A-Za-z_]*?(\d+)\.(\d+)`)

// SSHVersion is what the installed ssh can do, read by running ssh -V once. Build one per process with
// NewSSHVersion and hand it to every SSH value and scan of that process. A nil SSHVersion reads the banner on each use.
type SSHVersion struct {
	knownHostsCommand func() bool
}

// NewSSHVersion returns a memo that reads the ssh banner on first use and keeps the answer, and the warning about it, for good.
func NewSSHVersion() *SSHVersion {
	return &SSHVersion{knownHostsCommand: sync.OnceValue(readKnownHostsCommand)}
}

func (v *SSHVersion) knownHostsCommandOff() []string {
	supported := readKnownHostsCommand
	if v != nil {
		supported = v.knownHostsCommand
	}
	if !supported() {
		return nil
	}
	return []string{"-o", "KnownHostsCommand=none"}
}

func readKnownHostsCommand() bool {
	banner, err := exec.CommandContext(context.Background(), "ssh", "-V").CombinedOutput()
	if err != nil {
		slog.Warn("ssh -V failed: a KnownHostsCommand in ~/.ssh/config is left as it is for herrscher's connections", "err", err)
		return false
	}
	atLeast, readable := versionAtLeast(banner, knownHostsCommandMajor, knownHostsCommandMinor)
	switch {
	case !readable:
		slog.Warn("ssh -V printed no OpenSSH version: a KnownHostsCommand in ~/.ssh/config is left as it is for herrscher's connections")
		return false
	case !atLeast:
		slog.Warn("ssh is older than OpenSSH 8.5: a KnownHostsCommand in ~/.ssh/config cannot be switched off for herrscher's connections")
		return false
	default:
		return true
	}
}

func versionAtLeast(banner []byte, major, minor int) (bool, bool) {
	match := sshVersionPattern.FindSubmatch(banner)
	if match == nil {
		return false, false
	}
	gotMajor, errMajor := strconv.Atoi(string(match[1]))
	gotMinor, errMinor := strconv.Atoi(string(match[2]))
	if errMajor != nil || errMinor != nil {
		return false, false
	}
	return gotMajor > major || (gotMajor == major && gotMinor >= minor), true
}

// IsTransportFailure reports whether err is ssh itself failing to reach or log into the target, which is a fault
// that may pass, as opposed to a command that ran on the target and answered no.
func IsTransportFailure(err error) bool {
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	return ok && exitErr.ExitCode() == sshTransportExit
}
