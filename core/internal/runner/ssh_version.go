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

var sshVersionPattern = regexp.MustCompile(`OpenSSH[\w_]*?(\d+)\.(\d+)`)

var (
	knownHostsCommandOnce sync.Once
	knownHostsCommandOK   bool
)

func knownHostsCommandOff() []string {
	knownHostsCommandOnce.Do(func() {
		knownHostsCommandOK = sshAtLeast(knownHostsCommandMajor, knownHostsCommandMinor)
		if !knownHostsCommandOK {
			slog.Warn("ssh is older than OpenSSH 8.5: a KnownHostsCommand in ~/.ssh/config cannot be switched off for herrscher's connections")
		}
	})
	if !knownHostsCommandOK {
		return nil
	}
	return []string{"-o", "KnownHostsCommand=none"}
}

func sshAtLeast(major, minor int) bool {
	out, _ := exec.CommandContext(context.Background(), "ssh", "-V").CombinedOutput()
	return versionAtLeast(out, major, minor)
}

func versionAtLeast(banner []byte, major, minor int) bool {
	match := sshVersionPattern.FindSubmatch(banner)
	if match == nil {
		return false
	}
	gotMajor, errMajor := strconv.Atoi(string(match[1]))
	gotMinor, errMinor := strconv.Atoi(string(match[2]))
	if errMajor != nil || errMinor != nil {
		return false
	}
	return gotMajor > major || (gotMajor == major && gotMinor >= minor)
}

// IsTransportFailure reports whether err is ssh itself failing to reach or log into the target, which is a fault
// that may pass, as opposed to a command that ran on the target and answered no.
func IsTransportFailure(err error) bool {
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	return ok && exitErr.ExitCode() == sshTransportExit
}
