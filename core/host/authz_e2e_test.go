//go:build !windows

package host

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTheSameArgvIsRefusedOnOneSocketAndRunOnTheOther(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if addErr := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "s1"}, nil); addErr != nil {
		t.Fatalf("AddSession: %v", addErr)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	if approveErr := mountApproveFamily(reg, newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, approvalTab, sessionTab, nil); approveErr != nil {
		t.Fatalf("mountApproveFamily: %v", approveErr)
	}
	h := testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})

	operatorSock := testSocketPath(t, "op.sock")
	sessionSock := testSocketPath(t, "s1.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveTestCommandSocket(ctx, t, isolatedRuntimeDir(t), operatorSock, asOperator{disp: h, lang: h.textLanguage(), messages: clitext.NewMessages()}, defaultCommandReadTimeout)
	serveTestCommandSocket(ctx, t, isolatedRuntimeDir(t), sessionSock, asSession{disp: h, session: "s1", lang: h.sessionLanguageSource("s1"), messages: clitext.NewMessages()}, defaultCommandReadTimeout)

	argv := []string{"approve", "rule", "allow Bash(*)"}

	out, _, err := dispatchLiveCommand(ctx, newHostMessages(), isolatedRuntimeDir(t), operatorSock, argv)
	if err != nil {
		t.Fatalf("the operator socket was refused: %v", err)
	}
	if out == "" {
		t.Fatal("the operator's call produced nothing")
	}

	_, _, err = dispatchLiveCommand(ctx, newHostMessages(), isolatedRuntimeDir(t), sessionSock, argv)
	if err == nil {
		t.Fatal("the same argv on the session socket must be refused")
	}
	if !strings.Contains(err.Error(), "approve rule") {
		t.Fatalf("refusal %q must name the verb", err)
	}

	if got := len(st.ApprovalRules()); got != 1 {
		t.Fatalf("%d rules stored, want 1", got)
	}
}

func TestServedOperatorSocketFollowsTheLiveLanguage(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	live := newOperatorLanguage(i18n.English)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountScheduleFamily(reg, newHostMessages(), clitext.NewMessages(), live.Get, st, fakeAgents{known: make(map[string]bool)}, &schedulerSlot{}); err != nil {
		t.Fatalf("mountScheduleFamily: %v", err)
	}
	h := testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, lang: i18n.English, language: live.Get, live: make(map[string]liveSession)})
	layout := isolatedRuntimeDir(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if _, err := serveHubSockets(ctx, layout, "served", h); err != nil {
		t.Fatalf("serveHubSockets: %v", err)
	}
	live.set(i18n.French)
	_, _, err := dispatchLiveCommand(ctx, newHostMessages(), layout, CommandSocketPathIn(layout, "served"), []string{"schedule", "rm", "--name", "fantome"})
	if err == nil {
		t.Fatal("schedule rm of an unknown schedule succeeded")
	}
	if want := notFoundScheduleText(i18n.French, "fantome"); err.Error() != want {
		t.Fatalf("the served operator socket replied %q, want the french %q", err.Error(), want)
	}
}
