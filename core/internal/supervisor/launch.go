package supervisor

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"strconv"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/control"
)

func (s *Supervisor) bridgeArgs(sess Session) []string {
	args := []string{
		"bridge", "-c", sess.ChannelID, "--cmd", sess.Command, "--session", sess.Name,
		"--hub-socket", control.SocketPath(s.needs.Layout, s.needs.InstanceID, sess.Name),
	}
	if sess.Project != "" {
		args = append(args, "--project", sess.Project)
	}
	if sess.Agent != "" {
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
	if sess.Model != "" {
		args = append(args, "--model", sess.Model)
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
	if s.needs.AgentsRoot != "" {
		args = append(args, "--agents-root", s.needs.AgentsRoot)
	}
	return args
}

func (s *Supervisor) runBridgeCommand(ctx context.Context, sess Session) {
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
	if sess.Host == "" && s.needs.LocalPrepare != nil {
		s.needs.LocalPrepare(ctx, sess)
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

func (s *Supervisor) bridgeCommand(ctx context.Context, sess Session) (*exec.Cmd, error) {
	if sess.Host != "" {
		return s.remoteBridgeCommand(ctx, sess)
	}
	args := s.bridgeArgs(sess)
	if s.needs.StatePath != "" {
		args = append(args, "--state", s.needs.StatePath)
	}
	cmd := exec.CommandContext(ctx, s.needs.Bin, args...)
	configureBridgeCommand(ctx, cmd)
	cmd.Dir = sess.Dir
	cmd.Env = append(gitenv.Environ(), s.bridgeEnv(sess.Name)...)
	cmd.Env = append(cmd.Env, envx.SessionVar+"="+sess.Name)
	if s.needs.SessionToken != nil {
		cmd.Env = append(cmd.Env, envx.SessionTokenVar+"="+s.needs.SessionToken(sess.Name))
	}
	if s.needs.CommandSocket != nil {
		cmd.Env = append(cmd.Env, envx.CommandSocketVar+"="+s.needs.CommandSocket(sess.Name))
	}
	cmd.Env = backend.MergeEnv(cmd.Env, s.approvalsEnv(sess, s.needs.Bin))
	return cmd, nil
}

func (s *Supervisor) approvalsEnv(sess Session, bin string) map[string]string {
	if s.needs.Ungated == nil || s.needs.Ungated(sess.Vendor) != nil {
		return nil
	}
	return backend.ApprovalsEnv(sess.Name, sess.Approvals, bin)
}
