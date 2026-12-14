package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	knownHostFields           = 3
	scratchDirPerm            = 0o700
	pinnedFilePerm            = 0o600
	rsaHostKeyType            = "ssh-rsa"
	minRSAHostKeyBits         = 3072
	noMatchingHostKeyType     = "no matching host key type found"
	hostKeyVerificationFailed = "Host key verification failed."
	ecdsaKeyTypePrefix        = "ecdsa-sha2-"
)

// ErrHostKeyUnreadable reports that no host key could be learned from the target.
var ErrHostKeyUnreadable = localized.NewSentinel(clitext.HostFaultKeyUnreadable, "the ssh host key could not be read")

// ErrBinaryChanged reports a herrscher binary whose digest is not the recorded one.
var ErrBinaryChanged = localized.NewSentinel(clitext.HostFaultBinaryChanged, "the herrscher binary on the host is not the one recorded")

// ErrDigestUnreadable reports a digest command whose output is not a SHA256.
var ErrDigestUnreadable = localized.NewSentinel(clitext.HostFaultDigestUnread, "the binary digest could not be read")

// ErrDigestCommand reports a digest command that failed on the target: the binary is missing or the tool is absent.
var ErrDigestCommand = localized.NewSentinel(clitext.HostFaultDigestCommand, "the binary digest command failed on the host")

// ErrLoadUnreadable reports a load average command whose output has no number.
var ErrLoadUnreadable = localized.NewSentinel(clitext.HostFaultLoadUnread, "the load average could not be read")

// ErrResourcesUnreadable reports a CPU and memory command whose output lacks either figure.
var ErrResourcesUnreadable = errors.New("the cpu count and memory could not be read")

// ErrRSAKeyTooShort reports an RSA host key shorter than minRSAHostKeyBits.
var ErrRSAKeyTooShort = localized.NewSentinel(clitext.HostFaultRSAKeyShort, "the host RSA key is shorter than 3072 bits and is refused")

// ErrHostKeyTypeUnsupported reports a host whose sshd offers no key type herrscher accepts: ed25519, or RSA of 3072 bits or more.
var ErrHostKeyTypeUnsupported = localized.NewSentinel(clitext.HostFaultHostKeyType, "the host offers no ed25519 host key and no RSA host key of 3072 bits or more: add an ed25519 host key to it, then learn it again with `herrscher host trust`, giving the host name and the fingerprint it shows")

// ErrPinnedHostKeyECDSA reports a host pinned with an ECDSA key, which the ssh options herrscher passes no longer accept.
var ErrPinnedHostKeyECDSA = localized.NewSentinel(clitext.HostFaultPinnedECDSA, "the host is pinned with an ECDSA host key, which herrscher no longer accepts: add an ed25519 host key to the host, then learn it again with `herrscher host trust`, giving the host name and the fingerprint it shows")

// ErrKnownHostsPath reports a known_hosts path that ssh options cannot carry.
var ErrKnownHostsPath = localized.NewSentinel(clitext.HostFaultKnownHostsPath, "the known_hosts path cannot be quoted for ssh")

// HostKey is the public key an ssh server presents, kept as the line a known_hosts file holds, its key type and its
// SHA256 fingerprint.
type HostKey struct {
	Type        string
	Line        string
	Fingerprint string
}

// ParseHostKey reads a known_hosts line and fingerprints its key the way ssh-keygen -l does.
func ParseHostKey(line string) (HostKey, error) {
	fields := strings.Fields(line)
	if len(fields) < knownHostFields {
		return HostKey{}, fmt.Errorf("%w: %q", ErrHostKeyUnreadable, line)
	}
	blob, err := base64.StdEncoding.DecodeString(fields[2])
	if err != nil {
		return HostKey{}, fmt.Errorf("%w: %w", ErrHostKeyUnreadable, err)
	}
	sum := sha256.Sum256(blob)
	return HostKey{Type: fields[1], Line: strings.Join(fields[:3], " "), Fingerprint: "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])}, nil
}

// ScanHostKey connects to target once and returns the key its server presented. The connection learns the key into a
// throwaway file, never into the operator's known_hosts, and the login that follows is allowed to fail: the key is
// already known by then.
func ScanHostKey(ctx context.Context, target string, version *SSHVersion) (HostKey, error) {
	if err := CheckTarget(target); err != nil {
		return HostKey{}, err
	}
	dir, err := os.MkdirTemp("", "herrscher-hostkey-")
	if err != nil {
		return HostKey{}, err
	}
	defer removeScratch(dir)
	learned := filepath.Join(dir, "known_hosts")
	args, err := scanArgs(ctx, learned, version)
	if err != nil {
		return HostKey{}, err
	}
	cmd := exec.CommandContext(ctx, "ssh", append(args, "--", target, "true")...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	data, readErr := fs.ReadFile(os.DirFS(dir), filepath.Base(learned))
	if readErr != nil {
		return HostKey{}, scanFailure(stderr.String(), runErr)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) != "" {
			return ParseHostKey(line)
		}
	}
	return HostKey{}, scanFailure(stderr.String(), runErr)
}

func scanFailure(stderr string, runErr error) error {
	if strings.Contains(stderr, noMatchingHostKeyType) {
		return fmt.Errorf("%w: %s", ErrHostKeyTypeUnsupported, failureText(stderr, runErr))
	}
	return fmt.Errorf("%w: %s", ErrHostKeyUnreadable, failureText(stderr, runErr))
}

func scanArgs(ctx context.Context, learned string, version *SSHVersion) ([]string, error) {
	algorithms, err := version.algorithmOptions(ctx)
	if err != nil {
		return nil, err
	}
	args := []string{
		"-o", batchModeOption,
		"-o", "ConnectTimeout=10",
		"-o", "PreferredAuthentications=none",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "UserKnownHostsFile=\"" + learned + "\"",
		"-o", "GlobalKnownHostsFile=" + os.DevNull,
		"-o", "ControlMaster=no",
		"-o", "ControlPath=none",
	}
	args = append(args, algorithms...)
	return append(args, version.knownHostsCommandOff(ctx)...), nil
}

// CheckHostKeyStrength refuses an RSA host key shorter than 3072 bits. Other key types pass unchanged.
func CheckHostKeyStrength(ctx context.Context, key HostKey) error {
	if key.Type != rsaHostKeyType {
		return nil
	}
	bits, err := rsaKeyBits(ctx, key.Line)
	if err != nil {
		return err
	}
	if bits < minRSAHostKeyBits {
		return fmt.Errorf("%w: %d bits", ErrRSAKeyTooShort, bits)
	}
	return nil
}

func rsaKeyBits(ctx context.Context, line string) (int, error) {
	dir, err := os.MkdirTemp("", "herrscher-keybits-")
	if err != nil {
		return 0, err
	}
	defer removeScratch(dir)
	path := filepath.Join(dir, "host.pub")
	if writeErr := os.WriteFile(path, []byte(line+"\n"), pinnedFilePerm); writeErr != nil {
		return 0, writeErr
	}
	out, err := exec.CommandContext(ctx, "ssh-keygen", "-lf", path).Output()
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrHostKeyUnreadable, commandError(err))
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return 0, fmt.Errorf("%w: %q", ErrHostKeyUnreadable, out)
	}
	bits, err := strconv.Atoi(fields[0])
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrHostKeyUnreadable, err)
	}
	return bits, nil
}

func removeScratch(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		slog.Warn("remove scratch directory", "dir", dir, "err", err)
	}
}

func (s SSH) commandError(err error) error {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && strings.Contains(string(exitErr.Stderr), hostKeyVerificationFailed) && s.pinnedWithECDSA() {
		return fmt.Errorf("host %q: %w: %w", s.Target, ErrPinnedHostKeyECDSA, commandError(err))
	}
	return commandError(err)
}

func (s SSH) pinnedWithECDSA() bool {
	if s.KnownHosts == "" {
		return false
	}
	data, err := os.ReadFile(s.KnownHosts)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= knownHostFields && strings.HasPrefix(fields[1], ecdsaKeyTypePrefix) {
			return true
		}
	}
	return false
}

func failureText(stderr string, runErr error) string {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return msg
	}
	if runErr != nil {
		return runErr.Error()
	}
	return "no key was presented"
}

// PinHostKey writes key as the only line of the known_hosts file at path, replacing whatever it held.
func PinHostKey(path string, key HostKey) error {
	if err := CheckKnownHostsPath(path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), scratchDirPerm); err != nil {
		return err
	}
	return atomicfile.Write(path, []byte(key.Line+"\n"), pinnedFilePerm)
}

// StagePinHostKey writes key to a fresh file beside path and returns its name. The pin is not live until CommitPin
// renames it over path, so a caller that fails before recording the pin leaves the file at path untouched.
func StagePinHostKey(path string, key HostKey) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), scratchDirPerm); err != nil {
		return "", err
	}
	sweepStalePins(path)
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.staging")
	if err != nil {
		return "", err
	}
	staged := file.Name()
	if err := file.Close(); err != nil {
		DiscardPin(staged)
		return "", err
	}
	if err := PinHostKey(staged, key); err != nil {
		DiscardPin(staged)
		return "", err
	}
	return staged, nil
}

const stalePinAge = time.Hour

func sweepStalePins(path string) {
	dir := filepath.Dir(path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		slog.Warn("list staged known_hosts", "dir", dir, "err", err)
		return
	}
	prefix := filepath.Base(path) + "."
	cutoff := time.Now().Add(-stalePinAge)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".staging") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr == nil && info.ModTime().Before(cutoff) {
			DiscardPin(filepath.Join(dir, name))
		}
	}
}

// CommitPin puts a staged pin in place of the known_hosts file at path.
func CommitPin(staged, path string) error {
	return os.Rename(staged, path)
}

// DiscardPin removes a staged pin that was never committed. It is safe on a name that is already gone.
func DiscardPin(staged string) {
	if err := os.Remove(staged); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("remove staged known_hosts", "file", staged, "err", err)
	}
}

// CheckKnownHostsPath rejects a path that cannot sit between the quotes of an ssh option.
func CheckKnownHostsPath(path string) error {
	if strings.ContainsAny(path, "\"\n\r") {
		return fmt.Errorf("%w: %q", ErrKnownHostsPath, path)
	}
	return nil
}

const binaryDigestScript = `if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi`

// BinaryDigestArgv is the command that prints the SHA256 of bin on a machine, whichever digest tool it has.
func BinaryDigestArgv(bin string) []string {
	return []string{"sh", "-c", binaryDigestScript, "sh", bin}
}

// ParseDigest reads the hex digest that a sha256sum or shasum line starts with.
func ParseDigest(out string) (string, error) {
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return "", ErrDigestUnreadable
	}
	if _, err := hex.DecodeString(fields[0]); err != nil || len(fields[0]) != sha256.Size*2 {
		return "", fmt.Errorf("%w: %q", ErrDigestUnreadable, out)
	}
	return strings.ToLower(fields[0]), nil
}

// FileSHA256 digests a local file, the value a copied binary must still match.
func FileSHA256(path string) (string, error) {
	data, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// BinaryDigest returns the SHA256 of bin on the target. A failure of ssh itself is returned as is, so a caller can
// tell it from a digest the target could not produce.
func (s SSH) BinaryDigest(ctx context.Context, bin string) (string, error) {
	out, err := s.Command(ctx, "", BinaryDigestArgv(bin)...).Output()
	if err != nil {
		if IsTransportFailure(err) {
			return "", fmt.Errorf("host %q: %w", s.Target, s.commandError(err))
		}
		return "", fmt.Errorf("%w: host %q: %w", ErrDigestCommand, s.Target, s.commandError(err))
	}
	return ParseDigest(string(out))
}

// VerifyBinary refuses a binary on the target whose digest is not want.
func (s SSH) VerifyBinary(ctx context.Context, bin, want string) error {
	got, err := s.BinaryDigest(ctx, bin)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%w: %s on %s is %s, recorded %s", ErrBinaryChanged, bin, s.Target, got, want)
	}
	return nil
}

// LoadArgv is the command that prints the 1-minute load average on Linux or macOS.
func LoadArgv() []string {
	return []string{"sh", "-c", "cat /proc/loadavg 2>/dev/null || sysctl -n vm.loadavg"}
}

// ParseLoad reads the 1-minute load average from the output of LoadArgv.
func ParseLoad(out string) (float64, error) {
	cleaned := strings.NewReplacer("{", " ", "}", " ").Replace(out)
	fields := strings.Fields(cleaned)
	if len(fields) == 0 {
		return 0, ErrLoadUnreadable
	}
	load, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrLoadUnreadable, out)
	}
	return load, nil
}

// Resources is the CPU count and the total memory of a host.
type Resources struct {
	CPUs        int
	MemoryBytes uint64
}

// ResourcesArgv prints the CPU count and total memory of a host, on Linux and on macOS.
func ResourcesArgv() []string {
	return []string{"sh", "-c", `echo "cpus $(nproc 2>/dev/null || sysctl -n hw.ncpu)"; if [ -r /proc/meminfo ]; then echo "memory_kb $(awk '/^MemTotal:/{print $2}' /proc/meminfo)"; else echo "memory_bytes $(sysctl -n hw.memsize)"; fi`}
}

const (
	resourceFieldCount = 2
	decimalBase        = 10
	uintBitSize        = 64
	bytesPerKiB        = 1 << 10
)

// ParseResources reads the output of ResourcesArgv, failing when either figure is missing.
func ParseResources(out string) (Resources, error) {
	var res Resources
	var haveCPUs, haveMemory bool
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) != resourceFieldCount {
			continue
		}
		if cpus, ok := parseCPUs(fields); ok {
			res.CPUs, haveCPUs = cpus, true
		}
		if memory, ok := parseMemory(fields); ok {
			res.MemoryBytes, haveMemory = memory, true
		}
	}
	if !haveCPUs || !haveMemory {
		return Resources{}, fmt.Errorf("%w: %q", ErrResourcesUnreadable, out)
	}
	return res, nil
}

func parseCPUs(fields []string) (int, bool) {
	if fields[0] != "cpus" {
		return 0, false
	}
	cpus, err := strconv.Atoi(fields[1])
	return cpus, err == nil && cpus > 0
}

func parseMemory(fields []string) (uint64, bool) {
	var unit uint64
	switch fields[0] {
	case "memory_kb":
		unit = bytesPerKiB
	case "memory_bytes":
		unit = 1
	default:
		return 0, false
	}
	value, err := strconv.ParseUint(fields[1], decimalBase, uintBitSize)
	if err != nil || value > math.MaxUint64/unit {
		return 0, false
	}
	return value * unit, true
}
