package runner

import (
	"context"
	"errors"
	"fmt"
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
	mlkemKEX               = "mlkem768x25519-sha256"
	sntrupKEX              = "sntrup761x25519-sha512"
	sntrupLegacyKEX        = "sntrup761x25519-sha512@openssh.com"
	mlkemMajor             = 9
	mlkemMinor             = 9
	sntrupLegacyMajor      = 8
	sntrupLegacyMinor      = 5
	signatureAlgorithms    = "ssh-ed25519,rsa-sha2-512"
)

// ErrSSHTooOld reports an installed ssh older than OpenSSH 8.5, which has no post-quantum key exchange to offer.
var ErrSSHTooOld = errors.New("OpenSSH 8.5 or newer is required for the post-quantum key exchange herrscher negotiates")

// ErrSSHVersionUnknown reports an installed ssh that does not print an OpenSSH version, so its algorithms cannot be chosen.
var ErrSSHVersionUnknown = errors.New("the installed ssh does not report an OpenSSH version, so herrscher cannot choose its key exchange")

var sshVersionPattern = regexp.MustCompile(`OpenSSH[A-Za-z_]*?(\d+)\.(\d+)`)

type sshRelease struct {
	major int
	minor int
}

func (r sshRelease) atLeast(major, minor int) bool {
	return r.major > major || (r.major == major && r.minor >= minor)
}

// SSHVersion is what the installed ssh can do, read by running ssh -V once. Build one per process with
// NewSSHVersion and hand it to every SSH value and scan of that process. A nil SSHVersion reads the banner on each use.
type SSHVersion struct {
	release func() (sshRelease, error)
}

// NewSSHVersion returns a memo that reads the ssh banner on first use and keeps the answer for good.
func NewSSHVersion() *SSHVersion {
	return &SSHVersion{release: sync.OnceValues(readSSHRelease)}
}

func (v *SSHVersion) current() (sshRelease, error) {
	if v == nil {
		return NewSSHVersion().release()
	}
	return v.release()
}

func (v *SSHVersion) knownHostsCommandOff() []string {
	release, err := v.current()
	if err != nil || !release.atLeast(knownHostsCommandMajor, knownHostsCommandMinor) {
		return nil
	}
	return []string{"-o", "KnownHostsCommand=none"}
}

func (v *SSHVersion) algorithmOptions() ([]string, error) {
	kex, err := v.kexAlgorithms()
	if err != nil {
		return nil, err
	}
	return []string{
		"-o", "KexAlgorithms=" + kex,
		"-o", "HostKeyAlgorithms=" + signatureAlgorithms,
		"-o", "PubkeyAcceptedAlgorithms=" + signatureAlgorithms,
	}, nil
}

func (v *SSHVersion) kexAlgorithms() (string, error) {
	release, err := v.current()
	if err != nil {
		return "", err
	}
	switch {
	case release.atLeast(mlkemMajor, mlkemMinor):
		return mlkemKEX + "," + sntrupKEX, nil
	case release.atLeast(sntrupLegacyMajor, sntrupLegacyMinor):
		return sntrupLegacyKEX, nil
	default:
		return "", fmt.Errorf("%w: found OpenSSH %d.%d", ErrSSHTooOld, release.major, release.minor)
	}
}

func readSSHRelease() (sshRelease, error) {
	banner, err := exec.CommandContext(context.Background(), "ssh", "-V").CombinedOutput()
	if err != nil {
		slog.Warn("ssh -V failed: herrscher cannot choose its ssh algorithms", "err", err)
		return sshRelease{}, fmt.Errorf("%w: %w", ErrSSHVersionUnknown, err)
	}
	release, ok := parseSSHRelease(banner)
	if !ok {
		slog.Warn("ssh -V printed no OpenSSH version: herrscher cannot choose its ssh algorithms")
		return sshRelease{}, ErrSSHVersionUnknown
	}
	return release, nil
}

func parseSSHRelease(banner []byte) (sshRelease, bool) {
	match := sshVersionPattern.FindSubmatch(banner)
	if match == nil {
		return sshRelease{}, false
	}
	major, errMajor := strconv.Atoi(string(match[1]))
	minor, errMinor := strconv.Atoi(string(match[2]))
	if errMajor != nil || errMinor != nil {
		return sshRelease{}, false
	}
	return sshRelease{major: major, minor: minor}, true
}

// IsTransportFailure reports whether err is ssh itself failing to reach or log into the target, which is a fault
// that may pass, as opposed to a command that ran on the target and answered no.
func IsTransportFailure(err error) bool {
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	return ok && exitErr.ExitCode() == sshTransportExit
}
