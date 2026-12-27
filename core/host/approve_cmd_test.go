package host

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func approveReg(t *testing.T, approvalTab *approvaldesk.Desk, sessionTab *sessionTable) (*cli.Registry, *state.State) {
	t.Helper()
	return approveRegIn(t, i18n.English, approvalTab, sessionTab)
}

func approveRegIn(t *testing.T, lang i18n.Language, approvalTab *approvaldesk.Desk, sessionTab *sessionTable) (*cli.Registry, *state.State) {
	t.Helper()
	return approveRegOn(t, filepath.Join(t.TempDir(), "state.json"), lang, approvalTab, sessionTab)
}

func approveRegOn(t *testing.T, path string, lang i18n.Language, approvalTab *approvaldesk.Desk, sessionTab *sessionTable) (*cli.Registry, *state.State) {
	t.Helper()
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountApproveFamily(reg, clitext.NewMessages(), fixedLanguage(lang), st, approvalTab, consentOver(st, approvalTab), sessionTab, accessOver(t, st, sessionTab), nil); err != nil {
		t.Fatalf("mountApproveFamily: %v", err)
	}
	return reg, st
}

func TestApproveRuleAddsListsRemoves(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveReg(t, approvalTab, sessionTab)
	ctx := context.Background()
	if _, err := reg.Dispatch(ctx, []string{"approve", "rule", "ask Bash(git push*)"}); err != nil {
		t.Fatalf("add: %v", err)
	}
	out, err := dispatchText(ctx, reg, []string{"approve", "rules"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out, "ask Bash(git push*)") {
		t.Fatalf("list %q must show the rule", out)
	}
	if _, err := reg.Dispatch(ctx, []string{"approve", "rule", "--rm", "ask Bash(git push*)"}); err != nil {
		t.Fatalf("rm: %v", err)
	}
	out, dispatchErr := dispatchText(ctx, reg, []string{"approve", "rules"})
	obs.LogCleanup(dispatchErr)
	if strings.Contains(out, "git push") {
		t.Fatalf("list %q must no longer show the rule", out)
	}
}

func TestApproveRuleRefusesNonsense(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, st := approveReg(t, approvalTab, sessionTab)
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "rule", "maybe Bash(ls)"}); err == nil {
		t.Fatal("an unparseable rule must be refused")
	}
	if len(st.ApprovalRules()) != 0 {
		t.Fatal("a refused rule must not have been stored")
	}
}

func TestApproveRuleWithoutArgumentIsRefused(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveReg(t, approvalTab, sessionTab)
	_, err := reg.Dispatch(context.Background(), []string{"approve", "rule"})
	if err == nil {
		t.Fatal("approve rule with no rule must be refused: the listing is approve rules")
	}
	if !strings.Contains(err.Error(), "approve rules") {
		t.Fatalf("err = %v, want it to name approve rules", err)
	}
}

func TestApproveRulesListsOneSession(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, st := approveReg(t, approvalTab, sessionTab)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if _, err := st.AddSessionApprovalRule("s1", "allow Read(*)"); err != nil {
		t.Fatalf("AddSessionApprovalRule: %v", err)
	}
	out, err := dispatchText(context.Background(), reg, []string{"approve", "rules", "--session", "s1"})
	if err != nil {
		t.Fatalf("approve rules --session s1: %v", err)
	}
	if !strings.Contains(out, "allow Read(*)") {
		t.Fatalf("out = %q, want the rule of s1", out)
	}
	positional, err := dispatchText(context.Background(), reg, []string{"approve", "rules", "s1"})
	if err != nil || positional != out {
		t.Fatalf("approve rules s1 = %q, %v, want the same listing as --session s1", positional, err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "rules", "--session", "ghost"}); err == nil {
		t.Fatal("an unknown session must be reported, not listed as empty")
	}
}

func TestApproveModeRefusesUnknownMode(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, st := approveReg(t, approvalTab, sessionTab)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "mode", "s1", "loose"}); err == nil {
		t.Fatal("an unknown mode must be refused")
	}
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "mode", "s1", "bypass"}); err != nil {
		t.Fatalf("bypass: %v", err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "mode", "--session", "s1", "strict"}); err != nil {
		t.Fatalf("mixed form: %v", err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "mode", "s1"}); err == nil {
		t.Fatal("a mode with no stance to set must be refused")
	}
}

func TestApproveModeRefusesPlanOnABackendThatCannotEnforceIt(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, st := approveReg(t, approvalTab, sessionTab)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	_, err := reg.Dispatch(context.Background(), []string{"approve", "mode", "s1", "plan"})
	if err == nil || !strings.Contains(err.Error(), "cannot run in plan mode") {
		t.Fatalf("approve mode plan = %v, want the plan refusal that session set-mode gives", err)
	}
	if got := sessionMode(st, "s1"); got != "" {
		t.Fatalf("a refused plan stored %q, want the mode kept", got)
	}
}

func TestApproveModeNamesEveryModeItAccepts(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveReg(t, approvalTab, sessionTab)
	_, usageErr := reg.Dispatch(context.Background(), []string{"approve", "mode"})
	_, unknownErr := reg.Dispatch(context.Background(), []string{"approve", "mode", "s1", "loose"})
	for _, mode := range approval.Modes() {
		if usageErr == nil || !strings.Contains(usageErr.Error(), mode.String()) {
			t.Fatalf("usage = %v, want the mode %q listed", usageErr, mode)
		}
		if unknownErr == nil || !strings.Contains(unknownErr.Error(), mode.String()) {
			t.Fatalf("unknown mode = %v, want the mode %q listed", unknownErr, mode)
		}
	}
}

func TestApproveModeUsageInFrenchListsEveryMode(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveRegIn(t, i18n.French, approvalTab, sessionTab)
	_, err := reg.Dispatch(context.Background(), []string{"approve", "mode"})
	if err == nil {
		t.Fatal("approve mode with no operand must be refused")
	}
	if !strings.Contains(err.Error(), "usage : ") {
		t.Fatalf("usage = %q, want the French usage line", err)
	}
	if !strings.Contains(err.Error(), clitext.Pipes(approval.ModeNames())) {
		t.Fatalf("usage = %q, want the full list %q", err, clitext.Pipes(approval.ModeNames()))
	}
}

func TestApproveEmptyJSONIsAnEmptyList(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveReg(t, approvalTab, sessionTab)
	for _, argv := range [][]string{{"approve", "rules", "--json"}, {"approve", "list", "--json"}} {
		out, err := dispatchText(context.Background(), reg, argv)
		if err != nil {
			t.Fatalf("%v: %v", argv, err)
		}
		if out != "[]" {
			t.Fatalf("%v answered %q, want []", argv, out)
		}
	}
}

func TestApproveHookIsNotAVerbTheDaemonAnswers(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveReg(t, approvalTab, sessionTab)
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "hook"}); err == nil {
		t.Fatal("`approve hook` must not be reachable through the registry")
	}
}

func TestApproveListEmpty(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveReg(t, approvalTab, sessionTab)
	out, err := dispatchText(context.Background(), reg, []string{"approve", "list"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if out == "" {
		t.Fatal("an empty list must say so rather than answer with nothing")
	}
}

func TestApproveAllowSettlesAWaitingRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
		approvalTab := testApprovals(t, servedTo(sessionTab))
		reg, _ := approveReg(t, approvalTab, sessionTab)
		pol := approval.Policy{{Decision: approval.Ask, Tool: "Bash", Pattern: "git push*"}}
		done := make(chan approval.Decision, 1)
		go func() {
			d, _ := askDesk(context.Background(), approvalTab, "s1", approval.Request{Tool: "Bash", Subject: "git push"}, pol, approval.ModeAsk, 5*time.Second)
			done <- d
		}()

		id := awaitPending(t, approvalTab, 1)[0].ID
		out, err := dispatchText(context.Background(), reg, []string{"approve", "allow", id})
		if err != nil {
			t.Fatalf("allow: %v", err)
		}
		if !strings.Contains(out, id) {
			t.Fatalf("out = %q, want the id it settled", out)
		}
		select {
		case d := <-done:
			if d != approval.Allow {
				t.Fatalf("got %q, want allow: the operator said so", d)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("the waiter never got the answer")
		}
	})
}

func TestApproveAllowUnknownIDReportsIt(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveReg(t, approvalTab, sessionTab)
	out, err := dispatchText(context.Background(), reg, []string{"approve", "allow", "nope"})
	if err == nil {
		t.Fatalf("out = %q, want an error: claiming success for a request nobody is waiting on reads as an allowed call", out)
	}
	if !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err = %v, want the id named", err)
	}
}

func TestApproveModeHooksTheSessionItSets(t *testing.T) {
	st := languageStore(t, state.Session{Person: authz.LocalPersonID, Name: "s1"})
	var hooked []string
	reg := cli.NewRegistry(clitext.NewMessages())
	hook := func(_ context.Context, session string) string {
		hooked = append(hooked, session+" "+sessionMode(st, session))
		return " (ungated)"
	}
	if err := mountApproveFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, nil, consentOver(st, nil), nil, accessOver(t, st, newSessionTable(clitext.NewMessages(), fixedLanguageSource(i18n.English), nil)), hook); err != nil {
		t.Fatal(err)
	}
	out, err := dispatchText(t.Context(), reg, []string{"approve", "mode", "s1", "strict"})
	if err != nil || !strings.HasSuffix(out, " (ungated)") {
		t.Fatalf("approve mode = %q, %v, want the hook warning appended", out, err)
	}
	if len(hooked) != 1 || hooked[0] != "s1 strict" {
		t.Fatalf("hooked = %v, want s1 once its mode is recorded", hooked)
	}
	if _, err := reg.Dispatch(t.Context(), []string{"approve", "mode", "s1", "nonsense"}); err == nil || len(hooked) != 1 {
		t.Fatalf("a refused mode hooked %v, err = %v", hooked, err)
	}
}

func sessionMode(st *state.State, name string) string {
	sess, _ := st.FindSession(name)
	return sess.Approvals
}
