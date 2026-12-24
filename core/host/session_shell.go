package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/boundedbuf"
)

const (
	paramCommand       = "cmd"
	shellTimeout       = 2 * time.Minute
	shellWaitDelay     = 2 * time.Second
	shellOutputCap     = 16 << 10
	shellToolName      = "Bash"
	shellExitFormat    = "\n[sortie %d]"
	shellTruncatedNote = "\n[output truncated]"
)

var (
	errShellRefused        = localized.NewSentinel(clitext.HostFaultShellRefused, "command refused")
	errEmptyShellCommand   = localized.NewSentinel(clitext.HostFaultEmptyShellCommand, "session shell: the command is empty")
	errUnknownShellSession = localized.NewSentinel(clitext.HostFaultUnknownShellSession, "session shell: unknown session")
	errRemoteShellSession  = localized.NewSentinel(clitext.HostFaultRemoteShellSession, "session shell: remote session, command refused")
)

func sessionShellVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, agents *agent.Store, approvals *approvaldesk.Desk, sessions *sessionTable) contracts.LeafNode {
	return contracts.Leaf(name("shell"), contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(runSessionShell(ctx, messages, lang, warn, store, agents, approvals, sessions, input.Get(paramName), input.Get(paramCommand)))
	}).Bound(approval.MaxWait+shellTimeout).Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).Access(authz.SessionResource).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true).Param(paramCommand, clitext.CmdParamSessionShellCmd, true).CommandLine()
}

func runSessionShell(ctx context.Context, messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, agents *agent.Store, approvals *approvaldesk.Desk, sessions *sessionTable, name, command string) (string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", errEmptyShellCommand
	}
	session, ok := store.FindSession(name)
	if !ok {
		return "", fmt.Errorf("%w %q", errUnknownShellSession, name)
	}
	if session.Host != "" {
		return "", fmt.Errorf("%w %q", errRemoteShellSession, name)
	}
	desk := newApprovalDesk(messages, lang, warn, store, agents, approvals, sessions)
	decision, reason := desk.decide(ctx, name, approval.Request{Tool: shellToolName, Subject: command})
	if decision != approval.Allow {
		return "", fmt.Errorf("%w: %s", errShellRefused, reason)
	}
	runCtx, cancel := context.WithTimeout(ctx, shellTimeout)
	defer cancel()
	out := boundedbuf.New(shellOutputCap)
	cmd := exec.CommandContext(runCtx, "sh", "-c", command)
	cmd.Env = sessionShellEnv()
	cmd.Dir = sessionDir(session)
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = shellWaitDelay
	runErr := cmd.Run()
	if errors.Is(runErr, exec.ErrWaitDelay) {
		runErr = nil
	}
	text := out.String()
	if out.Truncated() {
		text += shellTruncatedNote
	}
	var exit *exec.ExitError
	if errors.As(runErr, &exit) {
		return text + fmt.Sprintf(shellExitFormat, exit.ExitCode()), nil
	}
	return text, runErr
}

func sessionShellEnv() []string {
	return gitenv.Environ()
}
