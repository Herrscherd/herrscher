package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func approveAskWithToken(t *testing.T, sessionTab *sessionTable, token, session string) (string, error) {
	t.Helper()
	approvalTab := testApprovals(t)
	reg, _ := approveReg(t, approvalTab, sessionTab)
	ctx := context.Background()
	if token != "" {
		ctx = authz.WithCallerToken(ctx, token)
	}
	return dispatchText(ctx, reg, []string{"approve", "ask", "--session", session, "--tool", "Bash", "--subject", "ls -la"})
}

func TestApproveAskRefusesASessionWithoutAToken(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	if _, err := approveAskWithToken(t, sessionTab, "", "ghost"); err == nil {
		t.Fatal("approve ask answered for a session nobody issued a token to")
	}
}

func TestApproveAskRefusesAnEmptyTokenForAKnownSession(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	sessionTab.tokens.Issue("s1")
	_, err := approveAskWithToken(t, sessionTab, "", "s1")
	if !errors.Is(err, approvecmd.ErrAskUnauthenticated) {
		t.Fatalf("err = %v, want approve.ask_unauthenticated for a known session with an empty token", err)
	}
}

func TestClosedSessionTokenIsRevoked(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := testDriver(driverNeeds{name: "s1"})
	sessionTab.register(driver)
	old := sessionTab.tokens.Issue("s1")
	sessionTab.unregister(driver)
	if sessionTab.tokens.Matches("s1", old) {
		t.Fatal("the token of a closed session still answers approvals")
	}
	recreated := sessionTab.tokens.Issue("s1")
	if recreated == old {
		t.Fatal("a session recreated under the same name kept the token of the closed one")
	}
	if sessionTab.tokens.Matches("s1", old) {
		t.Fatal("the closed session's token is accepted again after the name is reused")
	}
}

func TestApproveAskRefusesAGuessedToken(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	sessionTab.tokens.Issue("s1")
	if _, err := approveAskWithToken(t, sessionTab, "guess", "s1"); err == nil {
		t.Fatal("approve ask answered for a token that is not the session's")
	}
}

func TestApproveAskRefusesAnotherSessionsToken(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	sessionTab.tokens.Issue("A")
	tokenB := sessionTab.tokens.Issue("B")
	if _, err := approveAskWithToken(t, sessionTab, tokenB, "A"); err == nil {
		t.Fatal("approve ask answered for session A with B's token")
	}
	if _, err := approveAskWithToken(t, sessionTab, sessionTab.tokens.Issue("A"), "B"); err == nil {
		t.Fatal("approve ask answered for session B with A's token")
	}
}

func TestApproveAskAcceptsItsOwnSessionsToken(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	reg, _ := approveReg(t, approvalTab, sessionTab)
	ctx := context.Background()
	if _, err := reg.Dispatch(ctx, []string{"approve", "rule", "allow Bash(ls*)"}); err != nil {
		t.Fatalf("approve rule: %v", err)
	}
	ctx = authz.WithCallerToken(ctx, sessionTab.tokens.Issue("s1"))
	out, err := dispatchText(ctx, reg, []string{"approve", "ask", "--session", "s1", "--tool", "Bash", "--subject", "ls -la"})
	if err != nil {
		t.Fatalf("approve ask with its own token: %v", err)
	}
	if !strings.Contains(out, `"decision":"allow"`) {
		t.Fatalf("out = %q, want the rule's allow", out)
	}
}
