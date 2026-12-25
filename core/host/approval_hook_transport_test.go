package host

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/approvalsock"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalhook"
	"github.com/Herrscherd/herrscher/core/internal/lease"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

type hookRun struct {
	out, errOut string
	err         error
}

func TestAHookRefusedThroughTheTransportWithoutAnAskerWritesItsText(t *testing.T) {
	path := runtimetest.SocketPath(t, "approval.sock")
	backend, remote := remoteSessionOverMTLS(t)
	ran := make(chan hookRun, 1)
	remote.setDriver(func(ctx context.Context, asker contracts.ApprovalAsker) string {
		ran <- runHookOverSocket(ctx, t, path, asker)
		return ""
	})
	relay, ok := lease.Unwrap(backend).(remoteBackend).Backend.(approvalRelayingBackend)
	if !ok {
		t.Fatal("the remote session's backend must relay approvals through the transport proxy")
	}
	if _, err := relay.RespondWithApprovals(context.Background(), contracts.Prompt{Content: "clean up"}, nil); err != nil {
		t.Fatalf("RespondWithApprovals over mTLS: %v", err)
	}
	var run hookRun
	select {
	case run = <-ran:
	default:
		t.Fatal("the remote turn never ran its hook")
	}
	if run.err != nil {
		t.Fatalf("the hook could not deliver its decision: %v", run.err)
	}
	const want = "herrscher: this approval was refused because no one was available to answer it"
	assertHookDeniedWithReason(t, []byte(run.out), want)
	if !strings.Contains(run.errOut, want) {
		t.Fatalf("stderr %q, want the note %q", run.errOut, want)
	}
}

func runHookOverSocket(ctx context.Context, t *testing.T, path string, asker contracts.ApprovalAsker) hookRun {
	t.Helper()
	serveCtx, cancel := context.WithCancel(ctx)
	served := make(chan error, 1)
	go func() {
		served <- approvalsock.Serve(serveCtx, path, asker, approvalsock.WithErrorHandler(func(error) {}))
	}()
	run := runHookOnServedSocket(ctx, t, path)
	cancel()
	if err := <-served; err != nil && run.err == nil {
		run.err = err
	}
	return run
}

func runHookOnServedSocket(ctx context.Context, t *testing.T, path string) hookRun {
	t.Helper()
	if err := waitForSocket(ctx, t, path); err != nil {
		return hookRun{err: err}
	}
	var out, errOut bytes.Buffer
	hook := approvalhook.New(approvalhook.Needs{
		Messages: clitext.NewMessages(),
		Language: i18n.English,
		Getenv: func(name string) string {
			if name == approvalsock.EnvApprovalSocket {
				return path
			}
			return ""
		},
		AnswerWait: HookAnswerWait(),
		Socket:     func() string { return "" },
		Ask:        func(context.Context, approvalhook.Call) (string, bool, error) { return "", false, nil },
		Out:        &out,
		Warn:       &errOut,
	})
	err := hook.Answer(ctx, strings.NewReader(`{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git push"}}`))
	return hookRun{out: out.String(), errOut: errOut.String(), err: err}
}

func waitForSocket(ctx context.Context, t *testing.T, path string) error {
	t.Helper()
	var closeErr error
	awaitSignal(t, pollEvery(t, time.Millisecond), "the approval socket "+path+" accepts", func() bool {
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
		if err != nil {
			return false
		}
		closeErr = conn.Close()
		return true
	})
	return closeErr
}

func assertHookDeniedWithReason(t *testing.T, raw []byte, reason string) {
	t.Helper()
	var got struct {
		HookSpecificOutput struct {
			PermissionDecision       string `json:"permissionDecision"`
			PermissionDecisionReason string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("hook output %q: %v", raw, err)
	}
	if got.HookSpecificOutput.PermissionDecision != "deny" {
		t.Fatalf("got %q, want deny", got.HookSpecificOutput.PermissionDecision)
	}
	if !strings.Contains(got.HookSpecificOutput.PermissionDecisionReason, reason) {
		t.Fatalf("reason %q must carry what the operator typed", got.HookSpecificOutput.PermissionDecisionReason)
	}
}
