package host

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/service"
)

const (
	provisionRemoteLimit = 5 * time.Minute
	provisionLimit       = manager.ServiceBuildTimeout + provisionRemoteLimit
)

type hostRunner interface {
	Command(ctx context.Context, dir string, argv ...string) *exec.Cmd
	Copy(ctx context.Context, src, dst string) *exec.Cmd
	Describe() string
}

func runnerFor(messages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion, host fleet.Host) (hostRunner, error) {
	if host.SSH == "" {
		return runner.Local{}, nil
	}
	ssh, err := sshRunner(messages, lang, warn, layout, sshVersion, host)
	if err != nil {
		return nil, err
	}
	return ssh, nil
}

func sshRunner(messages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion, host fleet.Host) (runner.SSH, error) {
	if err := runner.CheckTarget(host.SSH); err != nil {
		return runner.SSH{}, err
	}
	controlPath, err := runner.ControlPathFor(layout, host.SSH)
	if err != nil {
		warnLiveCaused(messages, warn, lang, err, clitext.WarnSSHMultiplexingDisabled, map[string]any{clitext.ParamName: host.SSH})
	}
	transport := runner.SSH{Target: host.SSH, ControlPath: controlPath, Version: sshVersion}
	if host.HostKey == "" || host.KnownHosts == "" {
		return runner.SSH{}, withDetail(errHostKeyPinMissing, fmt.Sprintf("host %q", host.Name))
	}
	transport.KnownHosts = host.KnownHosts
	return transport, nil
}

func together(tasks ...func()) {
	var wg sync.WaitGroup
	for _, task := range tasks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			task()
		}()
	}
	wg.Wait()
}

func capture(ctx context.Context, run hostRunner, argv ...string) (string, error) {
	cmd := run.Command(ctx, "", argv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", &remoteStepError{Step: argv[0], Where: run.Describe(), Msg: msg, Cause: stepCause(ctx)}
	}
	return stdout.String(), nil
}

func stepCause(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.Join(ctx.Err(), errStepTimedOut)
	}
	return ctx.Err()
}

func platformFromUname(out string) (string, string, error) {
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) != unameFieldCount {
		return "", "", &platformUnreadableError{Output: strings.TrimSpace(out)}
	}
	var goos, goarch string
	switch strings.ToLower(fields[0]) {
	case "linux":
		goos = "linux"
	case "darwin":
		goos = "darwin"
	default:
		return "", "", &unsupportedOSError{OS: fields[0]}
	}
	switch strings.ToLower(fields[1]) {
	case "x86_64", "amd64":
		goarch = "amd64"
	case "aarch64", "arm64":
		goarch = "arm64"
	default:
		return "", "", &unsupportedArchError{Arch: fields[1]}
	}
	return goos, goarch, nil
}

func verifyCopiedBinary(ctx context.Context, run hostRunner, name, bin, want string) error {
	out, err := capture(ctx, run, runner.BinaryDigestArgv(bin)...)
	if err != nil {
		return err
	}
	got, err := runner.ParseDigest(out)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if got != want {
		return withDetail(runner.ErrBinaryChanged, fmt.Sprintf("%s on %s is %s, staged %s", bin, name, got, want))
	}
	return nil
}

type remoteTarget struct {
	goos, goarch, home string
}

func probeRemoteTarget(ctx context.Context, run hostRunner, host fleet.Host) (remoteTarget, error) {
	unameOut, err := capture(ctx, run, "uname", "-sm")
	if err != nil {
		return remoteTarget{}, err
	}
	goos, goarch, err := platformFromUname(unameOut)
	if err != nil {
		return remoteTarget{}, fmt.Errorf("%s: %w", host.Name, err)
	}
	homeOut, err := capture(ctx, run, "pwd")
	if err != nil {
		return remoteTarget{}, err
	}
	home := strings.TrimSpace(homeOut)
	if home == "" {
		return remoteTarget{}, &remoteHomeUnresolvedError{Host: host.Name}
	}
	return remoteTarget{goos: goos, goarch: goarch, home: home}, nil
}

const (
	incomingPrefix         = "herrscher.incoming"
	incomingStaleMinutes   = 60
	incomingCleanupTimeout = 30 * time.Second
)

func copyStaged(ctx context.Context, run hostRunner, staged, incoming string) error {
	copied := run.Copy(ctx, staged, incoming)
	var cpErr bytes.Buffer
	copied.Stderr = &cpErr
	if err := copied.Run(); err != nil {
		msg := strings.TrimSpace(cpErr.String())
		if msg == "" {
			msg = err.Error()
		}
		return &copyError{Where: run.Describe(), Msg: msg, Cause: ctx.Err()}
	}
	return nil
}

func installStaged(ctx context.Context, run hostRunner, host fleet.Host, staged, digest, binDir, bin string) error {
	sweepStaleIncoming(ctx, run, binDir)
	incoming := binDir + "/" + incomingPrefix + "-" + rand.Text()
	if err := moveIncoming(ctx, run, host, staged, digest, incoming, bin); err != nil {
		return discardIncoming(ctx, run, incoming, err)
	}
	return nil
}

func moveIncoming(ctx context.Context, run hostRunner, host fleet.Host, staged, digest, incoming, bin string) error {
	if err := copyStaged(ctx, run, staged, incoming); err != nil {
		return err
	}
	if err := verifyCopiedBinary(ctx, run, host.Name, incoming, digest); err != nil {
		return err
	}
	if _, err := capture(ctx, run, "chmod", "+x", incoming); err != nil {
		return err
	}
	_, err := capture(ctx, run, "mv", "-f", incoming, bin)
	return err
}

func discardIncoming(ctx context.Context, run hostRunner, incoming string, cause error) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), incomingCleanupTimeout)
	defer cancel()
	if _, err := capture(cleanupCtx, run, "rm", "-f", incoming); err != nil {
		return errors.Join(cause, err)
	}
	return cause
}

func sweepStaleIncoming(ctx context.Context, run hostRunner, binDir string) {
	_, err := capture(ctx, run, "find", binDir, "-maxdepth", "1", "-name", incomingPrefix+"*", "-mmin", "+"+strconv.Itoa(incomingStaleMinutes), "-delete")
	obs.LogCleanup(err)
}

func provisionHost(ctx context.Context, messages *clitext.Messages, lang languageSource, run hostRunner, host fleet.Host, src string) (fleet.Host, error) {
	if src == "" {
		return host, &noSourceCheckoutError{Host: host.Name}
	}
	target, err := probeRemoteTarget(ctx, run, host)
	if err != nil {
		return host, err
	}
	binDir := target.home + "/.herrscher/bin"
	bin := binDir + "/herrscher"
	if _, captureErr := capture(ctx, run, "mkdir", "-p", binDir); captureErr != nil {
		return host, captureErr
	}

	stage, err := os.MkdirTemp("", "herrscher-provision-")
	if err != nil {
		return host, err
	}
	defer func() { obs.LogCleanup(os.RemoveAll(stage)) }()
	staged := filepath.Join(stage, "herrscher")
	if buildErr := service.BuildFor(ctx, messages, clitext.CallerLanguage(ctx, lang), src, staged, target.goos, target.goarch); buildErr != nil {
		return host, buildErr
	}
	stagedDigest, err := runner.FileSHA256(staged)
	if err != nil {
		return host, err
	}
	if err := installStaged(ctx, run, host, staged, stagedDigest, binDir, bin); err != nil {
		return host, err
	}
	if _, err := capture(ctx, run, bin, "--help"); err != nil {
		return host, messages.CausedFailure(i18n.English, err, clitext.ProvisionSmoke, map[string]any{"Host": host.Name})
	}

	host.Bin, host.GOOS, host.GOARCH, host.BinSHA256 = bin, target.goos, target.goarch, stagedDigest
	host.Version = service.SourceVersion(ctx, src)
	return host, nil
}

type checkItem string

const (
	checkItemHerrscher checkItem = "herrscher"
	checkItemWorkspace checkItem = "workspace"
	checkItemGit       checkItem = "git"
)

func allCheckItems() []checkItem {
	return []checkItem{checkItemHerrscher, checkItemWorkspace, checkItemGit}
}

type hostReport struct {
	Host        string      `json:"host"`
	SSH         string      `json:"ssh,omitempty"`
	Reachable   bool        `json:"reachable"`
	Herrscher   string      `json:"herrscher,omitempty"`
	Drift       bool        `json:"drift,omitempty"`
	Workspace   *bool       `json:"workspace,omitempty"`
	Git         *bool       `json:"git,omitempty"`
	Unknown     []checkItem `json:"unknown,omitempty"`
	Sessions    int         `json:"sessions"`
	MaxSessions int         `json:"maxSessions,omitempty"`
	Load        *float64    `json:"load,omitempty"`
	Cores       int         `json:"cores,omitempty"`
	MemoryBytes uint64      `json:"memoryBytes,omitempty"`
	MemoryUsed  *uint64     `json:"memoryUsedBytes,omitempty"`
	KeyChanged  string      `json:"keyChanged,omitempty"`
	Notes       []string    `json:"notes,omitempty"`
}

func (rep *hostReport) recordUnreached(err error) {
	if errors.Is(err, errStepTimedOut) {
		rep.Unknown = allCheckItems()
		return
	}
	rep.Workspace, rep.Git = flagOf(false), flagOf(false)
}

func (rep *hostReport) recordUnknown(item checkItem, unknown bool) {
	if unknown {
		rep.Unknown = append(rep.Unknown, item)
	}
}

func flagOf(ok bool) *bool {
	return &ok
}

type checkNotes struct {
	messages *clitext.Messages
	lang     i18n.Language
}

func (n checkNotes) text(key clitext.Key, params clitext.Params) string {
	text, err := n.messages.Text(n.lang, key, params)
	if err != nil {
		return string(key)
	}
	return text
}

func (n checkNotes) caused(key clitext.Key, cause error) string {
	if errors.Is(cause, errStepTimedOut) {
		cause = errStepTimedOut
	}
	return n.text(key, nil) + n.messages.CauseDetail(n.lang, cause)
}

func checkHost(ctx context.Context, run hostRunner, host fleet.Host, wantVersion string, notes checkNotes) hostReport {
	rep := hostReport{Host: host.Name, SSH: host.SSH}
	if _, err := capture(ctx, run, valueTrue); err != nil {
		rep.Notes = append(rep.Notes, notes.caused(clitext.HostFaultUnreachable, err))
		rep.recordUnreached(err)
		return rep
	}
	rep.Reachable = true
	var binary binaryCheck
	var workspace, git checkStep
	together(
		func() { binary = checkBinary(ctx, run, host, wantVersion, notes) },
		func() { workspace = checkWorkspace(ctx, run, host, notes) },
		func() { git = checkGit(ctx, run, notes) },
	)
	rep.Herrscher, rep.Drift = binary.version, binary.drift
	rep.Workspace, rep.Git = workspace.flag(), git.flag()
	rep.recordUnknown(checkItemHerrscher, binary.unknown)
	rep.recordUnknown(checkItemWorkspace, workspace.unknown)
	rep.recordUnknown(checkItemGit, git.unknown)
	rep.Notes = append(rep.Notes, binary.notes...)
	rep.Notes = append(rep.Notes, workspace.notes...)
	rep.Notes = append(rep.Notes, git.notes...)
	return rep
}

type binaryCheck struct {
	version string
	drift   bool
	unknown bool
	notes   []string
}

type checkStep struct {
	ok      bool
	unknown bool
	notes   []string
}

func (step checkStep) flag() *bool {
	if step.unknown {
		return nil
	}
	return flagOf(step.ok)
}

func checkBinary(ctx context.Context, run hostRunner, host fleet.Host, wantVersion string, notes checkNotes) binaryCheck {
	if host.Bin == "" {
		return binaryCheck{notes: []string{notes.text(clitext.HostCheckNoProvision, clitext.Params{clitext.ParamHost: host.Name})}}
	}
	if _, err := capture(ctx, run, host.Bin, "--help"); err != nil {
		return binaryCheck{unknown: errors.Is(err, errStepTimedOut), notes: []string{notes.caused(clitext.HostCheckUnanswered, err)}}
	}
	check := binaryCheck{version: host.Version}
	if wantVersion != "" && host.Version != wantVersion {
		check.drift = true
		check.notes = []string{notes.text(clitext.HostCheckDrift, clitext.Params{
			clitext.ParamVersion: host.Version,
			clitext.ParamSource:  wantVersion,
			clitext.ParamHost:    host.Name,
		})}
	}
	return check
}

func checkWorkspace(ctx context.Context, run hostRunner, host fleet.Host, notes checkNotes) checkStep {
	if host.Workspace == "" {
		return checkStep{notes: []string{notes.text(clitext.HostCheckNoWorkspace, nil)}}
	}
	if _, err := capture(ctx, run, "test", "-d", host.Workspace); err != nil {
		if errors.Is(err, errStepTimedOut) {
			return checkStep{unknown: true, notes: []string{notes.caused(clitext.HostCheckWorkspaceTimeout, err)}}
		}
		return checkStep{notes: []string{notes.text(clitext.HostCheckWorkspaceMissing, clitext.Params{clitext.ParamPath: host.Workspace})}}
	}
	return checkStep{ok: true}
}

func checkGit(ctx context.Context, run hostRunner, notes checkNotes) checkStep {
	if _, err := capture(ctx, run, "git", "--version"); err != nil {
		if errors.Is(err, errStepTimedOut) {
			return checkStep{unknown: true, notes: []string{notes.caused(clitext.HostCheckGitTimeout, err)}}
		}
		return checkStep{notes: []string{notes.text(clitext.HostCheckGitMissing, nil)}}
	}
	return checkStep{ok: true}
}
