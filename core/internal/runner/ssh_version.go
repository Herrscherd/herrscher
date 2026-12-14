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
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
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
	sshVersionTimeout      = 5 * time.Second
)

// ErrSSHTooOld reports an installed ssh older than OpenSSH 8.5, which has no post-quantum key exchange to offer.
var ErrSSHTooOld = localized.NewSentinel(clitext.HostFaultSSHTooOld, "OpenSSH 8.5 or newer is required for the post-quantum key exchange herrscher negotiates: install it, or put that ssh first on the PATH")

// ErrSSHVersionUnknown reports an installed ssh that does not print an OpenSSH version, so its algorithms cannot be chosen.
var (
	ErrSSHVersionUnknown = localized.NewSentinel(clitext.HostFaultSSHNoVersion, "the installed ssh does not report an OpenSSH version, so herrscher cannot choose its key exchange: install OpenSSH 8.5 or newer, or put that ssh first on the PATH")
	sshVersionPattern    = regexp.MustCompile(`OpenSSH[A-Za-z_]*?(\d+)\.(\d+)`)
)

type sshRelease struct {
	major int
	minor int
}

func (r sshRelease) atLeast(major, minor int) bool {
	return r.major > major || (r.major == major && r.minor >= minor)
}

// SSHVersion is what the installed ssh can do, read by running ssh -V. A successful read is kept for the life of the
// process, a failed one is read again on the next use. Build one per process with NewSSHVersion and hand it to every
// SSH value and scan of that process. A nil SSHVersion reads the banner on each use.
type SSHVersion struct {
	mu      sync.Mutex
	read    func(context.Context) (sshRelease, error)
	release sshRelease
	known   bool
}

// NewSSHVersion returns a memo that reads the ssh banner on first use and keeps a successful answer.
func NewSSHVersion() *SSHVersion {
	return &SSHVersion{read: readSSHRelease}
}

func (v *SSHVersion) current(ctx context.Context) (sshRelease, error) {
	if v == nil {
		return readSSHRelease(ctx)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.known {
		return v.release, nil
	}
	release, err := v.read(ctx)
	if err != nil {
		return sshRelease{}, err
	}
	v.release, v.known = release, true
	return v.release, nil
}

func (v *SSHVersion) knownHostsCommandOff(ctx context.Context) []string {
	release, err := v.current(ctx)
	if err != nil || !release.atLeast(knownHostsCommandMajor, knownHostsCommandMinor) {
		return nil
	}
	return []string{"-o", "KnownHostsCommand=none"}
}

func (v *SSHVersion) algorithmOptions(ctx context.Context) ([]string, error) {
	kex, err := v.kexAlgorithms(ctx)
	if err != nil {
		return nil, err
	}
	return []string{
		"-o", "KexAlgorithms=" + kex,
		"-o", "HostKeyAlgorithms=" + signatureAlgorithms,
		"-o", "PubkeyAcceptedAlgorithms=" + signatureAlgorithms,
	}, nil
}

func (v *SSHVersion) kexAlgorithms(ctx context.Context) (string, error) {
	release, err := v.current(ctx)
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

func readSSHRelease(ctx context.Context) (sshRelease, error) {
	probeCtx, cancel := context.WithTimeout(ctx, sshVersionTimeout)
	defer cancel()
	banner, err := exec.CommandContext(probeCtx, "ssh", "-V").CombinedOutput()
	if callerErr := ctx.Err(); callerErr != nil {
		return sshRelease{}, callerErr
	}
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
