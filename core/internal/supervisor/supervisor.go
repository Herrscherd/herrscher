package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var (
	errUnknownHost        = errors.New("host is not registered")
	errHostNotProvisioned = errors.New("not provisioned")
)

const remoteCleanupTimeout = 15 * time.Second

// ErrStillStopping means a bridge loop has not returned within the grace the caller allowed:
// a start was refused and no new bridge launched, a stop was reported unfinished while the
// loop keeps stopping in the background, or a drain at shutdown ran out while a loop was still alive.
var ErrStillStopping = errors.New("the previous bridge of this session is still stopping")

// ErrNoRemoteRunDir is returned when a remote session has no folder on its host to start its bridge in.
var ErrNoRemoteRunDir = errors.New("the session has no folder on its host to start its bridge in")

// Supervisor manages one child `herrscher bridge` process per session.
type Supervisor struct {
	ctx              context.Context
	selfBin          string
	mu               sync.Mutex
	runs             map[string]*supervisedRun
	log              *slog.Logger
	sleep            func(time.Duration) <-chan time.Time
	now              func() time.Time
	run              func(context.Context, state.Session)
	metrics          *metrics.Registry
	agentsRoot       string
	statePath        string
	bridgeEnv        []string
	remoteEnv        []string
	runBridge        func(context.Context, state.Session)
	hosts            func(name string) (Placement, bool)
	instanceID       string
	runtime          runtimedir.Layout
	sessionCmdSocket func(session string) string
	sessionToken     func(session string) string
	gate             func(vendor string) string
	remoteDirOf      func(ctx context.Context, transport runner.SSH) (string, error)
	verifyBinary     func(ctx context.Context, transport runner.SSH, bin, digest string) error
	controlPathOf    func(target string) (string, error)
	failureSink      func(sess state.Session, stage Stage, err error)
	controlWarn      sync.Once
	localPrepare     func(ctx context.Context, sess state.Session)
	sshVersion       *runner.SSHVersion
	memory           memoryWatch
}

// SetHostLookup installs the resolver from a session's host name to a placement.
func (s *Supervisor) SetHostLookup(f func(name string) (Placement, bool)) { s.hosts = f }

// SetGateResolver wires the per-vendor approval granularity. It is the same
// answer the manager gets when it decides whether to warn, asked again here
// because only a backend that gates in-process has any use for the mode.
func (s *Supervisor) SetGateResolver(f func(vendor string) string) { s.gate = f }

// SetInstanceID records the daemon's instance, threaded to a remote bridge so
// its children resolve the same command socket this daemon listens on.
func (s *Supervisor) SetInstanceID(id string) { s.instanceID = id }

// SetCommandSocket names, per session, the command socket that session's
// processes dial. Forwarding it is what keeps the <capabilities> block honest
// over there: it tells the agent it can run `herrscher <verb>`, and on another
// machine that is only true if the socket followed. A capabilities block that
// lies is a bug, not a limitation.
//
// It is per session rather than one path for the daemon, because which listener
// a connection arrives on is what tells the daemon who is calling. A session
// pointed at the operator's socket would hold the operator's authority.
//
// A local bridge is given the very path this daemon bound, since a session's
// children must reach the daemon that started them and not the one the default
// state file happens to name.
func (s *Supervisor) SetCommandSocket(resolve func(session string) string) {
	s.sessionCmdSocket = resolve
}

// SetSessionToken installs the issuer of each session's approval token.
func (s *Supervisor) SetSessionToken(issue func(session string) string) {
	s.sessionToken = issue
}

type supervisedRun struct {
	cancel   context.CancelFunc
	done     chan struct{}
	stopping bool
}

func (s *Supervisor) bridgeArgs(sess state.Session) []string {
	args := []string{
		"bridge", "-c", sess.ChannelID, "--cmd", sess.Cmd, "--session", sess.Name,
		"--hub-socket", control.SocketPath(s.runtime, s.instanceID, sess.Name),
	}
	if p := sess.MemoryProject; p != "" {
		args = append(args, "--project", p)
	} else if sess.Project != "" {
		args = append(args, "--project", sess.Project)
	}
	if a := sess.MemoryAgent; a != "" {
		args = append(args, "--agent", a)
	} else if sess.Agent != "" {
		args = append(args, "--agent", sess.Agent)
	}
	if sess.ProjectPinned {
		args = append(args, "--project-pinned")
	}
	if sess.Backend != "" && sess.Backend != "stream" {
		args = append(args, "--backend", sess.Backend)
	}
	if sess.Vendor != "" {
		args = append(args, "--vendor", sess.Vendor)
	}
	if sess.Account != "" {
		args = append(args, "--account", sess.Account)
	}
	if sess.ModelID != "" {
		args = append(args, "--model", sess.ModelID)
	}
	if sess.Extractor != "" {
		args = append(args, "--extractor", sess.Extractor)
	}
	if sess.Journal != "" {
		args = append(args, "--journal", sess.Journal)
	}
	if sess.ConsolidateEvery > 0 {
		args = append(args, "--consolidate-every", strconv.Itoa(sess.ConsolidateEvery))
	}
	if sess.ResumeToken != "" {
		args = append(args, "--resume", sess.ResumeToken)
	}
	if s.agentsRoot != "" {
		args = append(args, "--agents-root", s.agentsRoot)
	}
	return args
}

// NewSupervisor builds a Supervisor bound to ctx whose sockets and control paths
// live in layout. sshVersion is the ssh memo of the process, shared with the host
// commands; nil reads the ssh banner on each use. It logs through a quiet default
// until SetLogger installs the daemon's operator logger.
func NewSupervisor(ctx context.Context, selfBin string, layout runtimedir.Layout, sshVersion *runner.SSHVersion) *Supervisor {
	sup := &Supervisor{
		verifyBinary: runner.VerifyBinaryOver,
		ctx:          ctx,
		selfBin:      selfBin,
		runs:         make(map[string]*supervisedRun),
		log:          obs.NewLogger(os.Stderr, slog.LevelInfo),
		sleep:        time.After,
		now:          time.Now,
		runtime:      layout,
		sshVersion:   sshVersion,
		memory:       defaultMemoryWatch(),
	}
	sup.runBridge = sup.runBridgeCommand
	sup.run = sup.runLoop
	return sup
}

// Stage names the step of a session's launch that failed.
type Stage int

const (
	// StageLaunch is a bridge that could not be started on this machine.
	StageLaunch Stage = iota + 1
	// StagePrepare is a remote host that could not be readied for the bridge.
	StagePrepare
	// StageWorkdir is a session whose folder is gone, so its bridge is not started.
	StageWorkdir
	// StageExited is a bridge that ended on its own, by a signal or a failing exit, without a stop asked by the operator.
	StageExited
)

// SetFailureSink installs the callback told of a session whose bridge could not
// start, so the operator sees the failure through the daemon's events.
func (s *Supervisor) SetFailureSink(f func(sess state.Session, stage Stage, err error)) {
	s.failureSink = f
}

// SetLogger installs the operator logger the supervisor logs restart events
// through (component=supervisor is attached for filtering).
func (s *Supervisor) SetLogger(l *slog.Logger) {
	s.log = l.With("component", "supervisor")
}

// SetMetrics installs the registry the supervisor records bridge restarts into.
func (s *Supervisor) SetMetrics(m *metrics.Registry) {
	s.metrics = m
}

// SetAgentsRoot records the agent-home directory threaded to each spawned bridge
// as --agents-root, so a bridge's delegation roster is read from the same store
// the daemon manages even under a non-default --state path.
func (s *Supervisor) SetAgentsRoot(root string) {
	s.agentsRoot = root
}

// SetStatePath records the daemon state file threaded to each local bridge as
// --state, so the bridge reads the model cache beside the state this daemon bound.
func (s *Supervisor) SetStatePath(path string) {
	s.statePath = path
}

// SetBridgeEnv records extra KEY=VALUE entries handed to every bridge child on
// top of the inherited environment. The composition root passes the captured
// gateway credentials here (see host.GatewayEnvPairs), which the daemon removed
// from its own environment so no vendor CLI can read them, and the summary of
// the verbs it dispatches (host.CapabilityEnvPair), which only the daemon holds.
func (s *Supervisor) SetBridgeEnv(kv []string) {
	s.bridgeEnv = append([]string(nil), kv...)
}

// SetRemoteBridgeEnv names the bridge environment entries a remote run receives.
func (s *Supervisor) SetRemoteBridgeEnv(names []string) {
	s.remoteEnv = append([]string(nil), names...)
}

// SetLocalPrepare wires what readies the worktree of a session on this machine before each launch of its bridge.
func (s *Supervisor) SetLocalPrepare(prepare func(ctx context.Context, sess state.Session)) {
	s.localPrepare = prepare
}

// Start launches a supervised bridge for sess (idempotent per name).
//
// It cannot fail, and says so: launching is handing the run loop a goroutine,
// and every way the bridge itself can fail happens later, inside that loop,
// where the supervisor's job is to retry rather than to report. An error return
// here would only be a nil every caller has to pretend to handle, which is what
// it was, at six call sites, two of them with an unreachable error branch.
//
// When a loop of the same name is still stopping, Start waits without bound for
// it to return before launching; StartWithin bounds that wait.
func (s *Supervisor) Start(sess state.Session) {
	s.startWithin(s.ctx, sess, nil)
}

// Stop terminates the bridge for name and waits until its supervised loop has
// returned. Callers may safely remove the bridge's working directory after Stop.
func (s *Supervisor) Stop(name string) error {
	return s.stopUntil(name, nil)
}

// Stopping returns the channel that closes when the loop held for name returns,
// while that loop is still stopping. It returns nil when no loop is stopping for
// name, including once the stop has finished.
func (s *Supervisor) Stopping(name string) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs[name]
	if !ok || !run.stopping {
		return nil
	}
	select {
	case <-run.done:
		return nil
	default:
		return run.done
	}
}

// Running reports whether a supervised loop is currently held for name. It is
// the one question an operator (or a test) can ask about a bridge that is not
// answering: whether the daemon still believes it is running one.
func (s *Supervisor) Running(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs[name]
	return ok && !run.stopping
}

// Restart synchronously replaces only sess.Name. The old process loop is fully
// stopped before the replacement is launched with sess's current Cmd/Vendor.
func (s *Supervisor) Restart(sess state.Session) error {
	if err := s.Stop(sess.Name); err != nil {
		return err
	}
	s.Start(sess)
	return nil
}

func (s *Supervisor) runLoop(ctx context.Context, sess state.Session) {
	backoff := obs.RestartBackoff()
	for {
		if ctx.Err() != nil {
			return
		}
		if dir, gone := MissingDir(sess); gone {
			s.reportFailure(sess, StageWorkdir, "the session folder is gone", fmt.Errorf("%w: %s", ErrWorkdirGone, dir))
			return
		}
		start := s.now()
		s.runBridge(ctx, sess)
		if ctx.Err() != nil {
			return
		}
		s.metrics.BridgeRestart()
		delay := backoff.Next(s.now().Sub(start))
		s.log.Warn("bridge exited, restarting", "session", sess.Name, "delay", delay)
		select {
		case <-ctx.Done():
			return
		case <-s.sleep(delay):
		}
	}
}

func (s *Supervisor) runBridgeCommand(ctx context.Context, sess state.Session) {
	runCtx, endRun := context.WithCancel(ctx)
	defer endRun()
	cmd, err := s.bridgeCommand(runCtx, sess)
	if err != nil {
		s.reportFailure(sess, StageLaunch, "cannot launch bridge", err)
		<-ctx.Done()
		return
	}
	defer closeRunStdin(cmd)
	if sess.Host != "" && !s.runRemotePrepare(ctx, sess) {
		return
	}
	if sess.Host == "" && s.localPrepare != nil {
		s.localPrepare(ctx, sess)
	}
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := s.runCommand(cmd, sess); err != nil {
		slog.Warn("supervised command exited with error", "err", err)
		if ctx.Err() == nil {
			s.reportExit(sess, err)
		}
	}
	if sess.Host != "" {
		s.cleanupRemote(ctx, sess)
	}
}

func (s *Supervisor) reportExit(sess state.Session, err error) {
	s.log.Error("session bridge ended unexpectedly", "session", sess.Name, "host", sess.Host, "err", err)
	if s.failureSink != nil {
		s.failureSink(sess, StageExited, err)
	}
}

func (s *Supervisor) cleanupRemote(ctx context.Context, sess state.Session) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), remoteCleanupTimeout)
	defer cancel()
	wipe, err := s.prepareRemote(ctx, sess)
	if err != nil {
		s.log.Warn("remote cleanup could not reach the host", "session", sess.Name, "host", sess.Host, "err", err)
		return
	}
	if removed := s.clearRemote(sess, wipe); len(removed) > 0 {
		s.log.Warn("remote socket outlived its run and was removed", "session", sess.Name, "host", sess.Host, "sockets", removed)
	}
}

func (s *Supervisor) clearRemote(sess state.Session, wipe *exec.Cmd) []string {
	out, err := wipe.Output()
	if err != nil {
		s.log.Warn("remote socket clearing failed", "session", sess.Name, "host", sess.Host, "err", err)
		return nil
	}
	return strings.Fields(string(out))
}

func (s *Supervisor) runRemotePrepare(ctx context.Context, sess state.Session) bool {
	prep, err := s.prepareRemote(ctx, sess)
	if err != nil {
		s.reportFailure(sess, StagePrepare, "cannot prepare the remote host", err)
		<-ctx.Done()
		return false
	}
	if removed := s.clearRemote(sess, prep); len(removed) > 0 {
		s.log.Warn("remote socket left by an earlier run was removed", "session", sess.Name, "host", sess.Host, "sockets", removed)
	}
	return true
}

func (s *Supervisor) bridgeCommand(ctx context.Context, sess state.Session) (*exec.Cmd, error) {
	if sess.Host != "" {
		return s.remoteBridgeCommand(ctx, sess)
	}
	args := s.bridgeArgs(sess)
	if s.statePath != "" {
		args = append(args, "--state", s.statePath)
	}
	cmd := exec.CommandContext(ctx, s.selfBin, args...)
	configureBridgeCommand(ctx, cmd)
	cmd.Dir = sess.RunDir()
	cmd.Env = append(gitenv.Environ(), s.bridgeEnv...)
	cmd.Env = append(cmd.Env, control.SessionVar+"="+sess.Name)
	if s.sessionToken != nil {
		cmd.Env = append(cmd.Env, control.ApprovalKeyVar+"="+s.sessionToken(sess.Name))
	}
	if s.sessionCmdSocket != nil {
		cmd.Env = append(cmd.Env, envx.CommandSocketVar+"="+s.sessionCmdSocket(sess.Name))
	}
	cmd.Env = contracts.MergeEnv(cmd.Env, s.approvalsEnv(sess, s.selfBin))
	return cmd, nil
}

func (s *Supervisor) approvalsEnv(sess state.Session, bin string) map[string]string {
	if s.gate == nil || s.gate(sess.Vendor) != string(contracts.GrainTool) {
		return nil
	}
	return contracts.ApprovalsEnv(sess.Name, sess.Approvals, bin)
}

func (s *Supervisor) remoteBridgeCommand(ctx context.Context, sess state.Session) (*exec.Cmd, error) {
	placement, err := s.placementFor(sess)
	if err != nil {
		return nil, err
	}
	if sess.RunDir() == "" {
		return nil, ErrNoRemoteRunDir
	}
	dir, transport, err := s.remoteSite(ctx, placement)
	if err != nil {
		return nil, err
	}
	if verifyErr := s.verifyBinary(ctx, transport, placement.Bin, placement.BinSHA256); verifyErr != nil {
		return nil, verifyErr
	}
	args := s.bridgeArgs(sess)
	for idx := range args {
		if args[idx] == "--hub-socket" && idx+1 < len(args) {
			args[idx+1] = control.RemoteSocketPath(dir, s.instanceID, sess.Name)
		}
	}
	args = append(args, "--env-stdin")
	transport.Forwards = s.forwardsFor(sess, dir)
	stdin, err := holdStdin(ctx, s.remoteEnvBlock(sess, dir))
	if err != nil {
		return nil, err
	}
	cmd := transport.OwnConnection().Command(ctx, sess.RunDir(), append([]string{placement.Bin}, args...)...)
	cmd.Stdin = stdin
	tieRemoteToDaemon(cmd)
	return cmd, nil
}

func holdStdin(ctx context.Context, block string) (*os.File, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	go writeEnvBlock(writer, block)
	go func() {
		<-ctx.Done()
		closeStdinWriter(writer)
	}()
	return reader, nil
}

func writeEnvBlock(writer *os.File, block string) {
	if _, err := writer.WriteString(block); err != nil {
		slog.Debug("remote bridge environment not delivered", "err", err)
	}
}

func closeStdinWriter(writer *os.File) {
	if err := writer.Close(); err != nil {
		slog.Debug("remote bridge stdin pipe close", "err", err)
	}
}

func closeRunStdin(cmd *exec.Cmd) {
	closer, ok := cmd.Stdin.(io.Closer)
	if !ok {
		return
	}
	if err := closer.Close(); err != nil {
		slog.Debug("remote bridge stdin close", "err", err)
	}
}

func (s *Supervisor) forwardsFor(sess state.Session, remoteDir string) []runner.Forward {
	fwd := []runner.Forward{{
		Remote: control.RemoteSocketPath(remoteDir, s.instanceID, sess.Name),
		Local:  control.SocketPath(s.runtime, s.instanceID, sess.Name),
	}}
	if s.sessionCmdSocket != nil {
		fwd = append(fwd, runner.Forward{
			Remote: control.RemoteCommandSocketPath(remoteDir, s.instanceID, sess.Name),
			Local:  s.sessionCmdSocket(sess.Name),
		})
	}
	return fwd
}

func (s *Supervisor) prepareRemote(ctx context.Context, sess state.Session) (*exec.Cmd, error) {
	placement, err := s.placementFor(sess)
	if err != nil {
		return nil, err
	}
	dir, transport, err := s.remoteSite(ctx, placement)
	if err != nil {
		return nil, err
	}
	transport.Forwards = s.forwardsFor(sess, dir)
	return transport.ClearForwards(ctx), nil
}

func (s *Supervisor) remoteEnvBlock(sess state.Session, remoteDir string) string {
	env := make(map[string]string)
	for _, kv := range s.bridgeEnv {
		if k, v, ok := strings.Cut(kv, "="); ok && slices.Contains(s.remoteEnv, k) {
			env[k] = v
		}
	}
	env["HERRSCHER_INSTANCE_ID"] = s.instanceID
	env["TMPDIR"] = "/tmp"
	env[control.SessionVar] = sess.Name
	if s.sessionCmdSocket != nil {
		env[envx.CommandSocketVar] = control.RemoteCommandSocketPath(remoteDir, s.instanceID, sess.Name)
	}
	if p, err := s.placementFor(sess); err == nil {
		for k, v := range s.approvalsEnv(sess, p.Bin) {
			env[k] = v
		}
	}
	return contracts.EncodeEnvSetting(env) + "\n"
}

func (s *Supervisor) controlPathFor(target string) (string, error) {
	if s.controlPathOf != nil {
		return s.controlPathOf(target)
	}
	return runner.ControlPathFor(s.runtime, target)
}

func (s *Supervisor) remoteSite(ctx context.Context, placement Placement) (string, runner.SSH, error) {
	controlPath, err := s.controlPathFor(placement.SSH)
	if err != nil {
		s.controlWarn.Do(func() {
			s.log.Warn("ssh multiplexing disabled, continuing without it", "host", placement.SSH, "err", err)
		})
	}
	transport := runner.SSH{Target: placement.SSH, ControlPath: controlPath, KnownHosts: placement.KnownHosts, Version: s.sshVersion}
	dir, err := s.remoteRuntimeDir(ctx, transport)
	return dir, transport, err
}

func (s *Supervisor) reportFailure(sess state.Session, stage Stage, msg string, err error) {
	s.log.Error("session failed to start", "session", sess.Name, "host", sess.Host, "stage", stage, "detail", msg, "err", err)
	if s.failureSink != nil {
		s.failureSink(sess, stage, err)
	}
}
