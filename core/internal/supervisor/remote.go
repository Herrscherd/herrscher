package supervisor

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/runner"
)

func (s *Supervisor) cleanupRemote(ctx context.Context, sess Session) {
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

func (s *Supervisor) clearRemote(sess Session, wipe *exec.Cmd) []string {
	out, err := wipe.Output()
	if err != nil {
		s.log.Warn("remote socket clearing failed", "session", sess.Name, "host", sess.Host, "err", err)
		return nil
	}
	return strings.Fields(string(out))
}

func (s *Supervisor) runRemotePrepare(ctx context.Context, sess Session) bool {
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

func (s *Supervisor) remoteBridgeCommand(ctx context.Context, sess Session) (*exec.Cmd, error) {
	placement, err := s.placementFor(sess)
	if err != nil {
		return nil, err
	}
	if sess.Dir == "" {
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
			args[idx+1] = control.RemoteSocketPath(dir, s.needs.InstanceID, sess.Name)
		}
	}
	args = append(args, "--env-stdin")
	transport.Forwards = s.forwardsFor(sess, dir)
	stdin, err := holdStdin(ctx, s.remoteEnvBlock(sess, dir))
	if err != nil {
		return nil, err
	}
	cmd := transport.OwnConnection().Command(ctx, sess.Dir, append([]string{placement.Bin}, args...)...)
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

func (s *Supervisor) forwardsFor(sess Session, remoteDir string) []runner.Forward {
	fwd := []runner.Forward{{
		Remote: control.RemoteSocketPath(remoteDir, s.needs.InstanceID, sess.Name),
		Local:  control.SocketPath(s.needs.Layout, s.needs.InstanceID, sess.Name),
	}}
	if s.needs.CommandSocket != nil {
		fwd = append(fwd, runner.Forward{
			Remote: control.RemoteCommandSocketPath(remoteDir, s.needs.InstanceID, sess.Name),
			Local:  s.needs.CommandSocket(sess.Name),
		})
	}
	return fwd
}

func (s *Supervisor) prepareRemote(ctx context.Context, sess Session) (*exec.Cmd, error) {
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

func (s *Supervisor) remoteEnvBlock(sess Session, remoteDir string) string {
	env := make(map[string]string)
	for _, kv := range s.bridgeEnv(sess.Name) {
		if k, v, ok := strings.Cut(kv, "="); ok && slices.Contains(s.needs.RemoteEnv, k) {
			env[k] = v
		}
	}
	env["HERRSCHER_INSTANCE_ID"] = s.needs.InstanceID
	env["TMPDIR"] = "/tmp"
	env[envx.SessionVar] = sess.Name
	if s.needs.CommandSocket != nil {
		env[envx.CommandSocketVar] = control.RemoteCommandSocketPath(remoteDir, s.needs.InstanceID, sess.Name)
	}
	if p, err := s.placementFor(sess); err == nil {
		for k, v := range s.approvalsEnv(sess, p.Bin) {
			env[k] = v
		}
	}
	return backend.EncodeEnvSetting(env) + "\n"
}

func (s *Supervisor) controlPathFor(target string) (string, error) {
	if s.controlPathOf != nil {
		return s.controlPathOf(target)
	}
	return runner.ControlPathFor(s.needs.Layout, target)
}

func (s *Supervisor) remoteSite(ctx context.Context, placement Placement) (string, runner.SSH, error) {
	controlPath, err := s.controlPathFor(placement.SSH)
	if err != nil {
		s.controlWarn.Do(func() {
			s.log.Warn("ssh multiplexing disabled, continuing without it", "host", placement.SSH, "err", err)
		})
	}
	transport := runner.SSH{Target: placement.SSH, ControlPath: controlPath, KnownHosts: placement.KnownHosts, Version: s.needs.SSHVersion}
	dir, err := s.remoteRuntimeDir(ctx, transport)
	return dir, transport, err
}

func (s *Supervisor) remoteRuntimeDir(ctx context.Context, transport runner.SSH) (string, error) {
	lookup := s.remoteDirOf
	if lookup == nil {
		lookup = runner.RemoteRuntimeDir
	}
	return lookup(ctx, transport)
}
