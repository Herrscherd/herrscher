//go:build !windows

package host

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalhook"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
)

func TestHookThroughTheCommandSocket(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	menus := &menuRecorder{menus: make(chan []contracts.Choice, 4)}
	reg := newApprovalRegistry(t, menus)
	sock := startApprovalSocket(t, reg)

	t.Setenv(envx.SessionVar, "s1")
	in := strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"git push origin master"}}`)
	var out, errOut bytes.Buffer
	done := runHookAsync(ctx, isolatedRuntimeDir(t), in, &out, &errOut, sock)

	id := awaitPendingApproval(t, menus.menus)
	if _, err := reg.Dispatch(ctx, []string{"approve", "deny", id, "--reason", "not today"}); err != nil {
		t.Fatalf("deny: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("the hook could not deliver its decision: %v", err)
	}
	assertHookDeniedWithReason(t, out.Bytes(), "not today")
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

type menuRecorder struct {
	fanRecorder

	menus chan []contracts.Choice
}

func (m *menuRecorder) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "rec", Capabilities: contracts.Capabilities{SelectMenus: true}}
}

func (m *menuRecorder) Menu(_ context.Context, _ contracts.Conversation, _ contracts.MessageID, _ string, choices []contracts.Choice) error {
	m.menus <- choices
	return nil
}

func newApprovalRegistry(t *testing.T, menus *menuRecorder) *cli.Registry {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(statePath, []byte(`{"sessions":[],"approvalTimeout":"3s"}`), 0o644); err != nil {
		t.Fatalf("write state: %v", err)
	}
	st, err := state.LoadState(statePath)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if err := st.AddApprovalRule("ask Bash(git push*)", approval.OriginManual); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	sessionTab := idleTable()
	t.Setenv(envx.SessionTokenVar, sessionTab.tokens.Issue("s1"))
	sessionTab.register(testDriver(driverNeeds{name: "s1", following: followedBy(plugin.GatewaySet{Gateway: menus, Reader: menus})}))
	approvals := testApprovals(t, servedTo(sessionTab))
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountApproveFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, approvals, consentOver(st, approvals), sessionTab, accessOver(t, st, sessionTab), nil); err != nil {
		t.Fatalf("mountApproveFamily: %v", err)
	}
	return reg
}

func startApprovalSocket(t *testing.T, reg *cli.Registry) string {
	t.Helper()
	sock := testSocketPath(t, "cmd.sock")
	daemontest.Serve(t, isolatedRuntimeDir(t), sock, textDispatch(reg))
	return sock
}

func runHookAsync(ctx context.Context, layout runtimedir.Layout, in io.Reader, out, errOut io.Writer, sock string) <-chan error {
	done := make(chan error, 1)
	socket := func() string { return sock }
	hook := approvalhook.New(approvalhook.Needs{
		Messages:   clitext.NewMessages(),
		Language:   i18n.English,
		Getenv:     os.Getenv,
		AnswerWait: agenttools.HookAnswerWait(),
		Socket:     socket,
		Ask:        agenttools.AskDaemon(layout, socket),
		Out:        out,
		Warn:       errOut,
	})
	go func() { done <- hook.Answer(ctx, in) }()
	return done
}

func awaitPendingApproval(t *testing.T, menus <-chan []contracts.Choice) string {
	t.Helper()
	select {
	case choices := <-menus:
		id, _, ok := approvalview.ParsePick(choices[0].Value)
		if !ok {
			t.Fatalf("approval menu value %q carries no id", choices[0].Value)
		}
		return id
	case <-time.After(5 * time.Second):
		t.Fatal("the hook never reached the operator's menu")
	}
	return ""
}
