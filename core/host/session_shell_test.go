package host

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func shellFixture(t *testing.T, mode string) (*state.State, *approvaldesk.Desk, *sessionTable, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1", Dir: dir}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if mode != "" {
		if err := st.SetSessionApprovals("s1", mode); err != nil {
			t.Fatalf("SetSessionApprovals: %v", err)
		}
	}
	return st, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), dir
}

func TestSessionShellRunsInTheSessionDirAndReturnsOutput(t *testing.T) {
	st, approvals, sessions, dir := shellFixture(t, "bypass")
	out, err := runSessionShell(context.Background(), clitext.NewMessages(), testLanguage(), io.Discard, st, nil, approvals, sessions, "s1", "pwd; echo bonjour")
	if err != nil {
		t.Fatalf("runSessionShell: %v", err)
	}
	if !strings.Contains(out, dir) || !strings.Contains(out, "bonjour") {
		t.Fatalf("output %q must show the session dir and the echo", out)
	}
}

func TestSessionShellReportsExitCode(t *testing.T) {
	st, approvals, sessions, _ := shellFixture(t, "bypass")
	out, err := runSessionShell(context.Background(), clitext.NewMessages(), testLanguage(), io.Discard, st, nil, approvals, sessions, "s1", "echo oops; exit 3")
	if err != nil {
		t.Fatalf("runSessionShell: %v", err)
	}
	if !strings.Contains(out, "oops") || !strings.Contains(out, "[sortie 3]") {
		t.Fatalf("output %q must keep the text and the exit code", out)
	}
}

func TestSessionShellGoesThroughTheApprovalPolicy(t *testing.T) {
	st, approvals, sessions, dir := shellFixture(t, "strict")
	unanswered, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := runSessionShell(unanswered, clitext.NewMessages(), testLanguage(), io.Discard, st, nil, approvals, sessions, "s1", "touch "+filepath.Join(dir, "x"))
	if !errors.Is(err, errShellRefused) {
		t.Fatalf("a strict session must refuse an unapproved command, got %v", err)
	}
}

func TestSessionShellRefusesEmptyAndUnknown(t *testing.T) {
	st, approvals, sessions, _ := shellFixture(t, "bypass")
	if _, err := runSessionShell(context.Background(), clitext.NewMessages(), testLanguage(), io.Discard, st, nil, approvals, sessions, "s1", "   "); err == nil {
		t.Fatal("an empty command must be refused")
	}
	if _, err := runSessionShell(context.Background(), clitext.NewMessages(), testLanguage(), io.Discard, st, nil, approvals, sessions, "nope", "ls"); err == nil {
		t.Fatal("an unknown session must be refused")
	}
}

func TestSessionShellRefusesARemoteSessionBeforeAnyApproval(t *testing.T) {
	st, approvals, sessions, dir := shellFixture(t, "bypass")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "distante", ChannelID: "c2", Dir: dir, Host: "box-distante"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	marker := filepath.Join(dir, "touched")
	_, err := runSessionShell(t.Context(), clitext.NewMessages(), testLanguage(), io.Discard, st, nil, approvals, sessions, "distante", "touch "+marker)
	if !errors.Is(err, errRemoteShellSession) {
		t.Fatalf("a remote session must be refused, got %v", err)
	}
	if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
		t.Fatal("a refused remote command must not run")
	}
}

func TestSessionShellReturnsWhenABackgroundChildHoldsOutput(t *testing.T) {
	st, approvals, sessions, _ := shellFixture(t, "bypass")
	started := time.Now()
	out, err := runSessionShell(t.Context(), clitext.NewMessages(), testLanguage(), io.Discard, st, nil, approvals, sessions, "s1", "sleep 6 & echo lance")
	if err != nil {
		t.Fatalf("runSessionShell: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("the call waited %v for a background child that kept the output pipe", elapsed)
	}
	if !strings.Contains(out, "lance") {
		t.Fatalf("output %q must keep the text of the command", out)
	}
}

func TestAnOperatorOfAnotherPersonCannotAnswerASessionShellApproval(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	for _, person := range []string{"sam", "alex"} {
		if err := st.AddPerson(organisation.Person{ID: person}); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if err := st.AddSessionInSlot(state.Session{Name: "s1", ChannelID: "c1", Dir: dir, Person: "sam"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if err := st.SetSessionApprovals("s1", "ask"); err != nil {
		t.Fatalf("SetSessionApprovals: %v", err)
	}
	if _, err := st.LinkIdentities("alex", []string{"chat:1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:1", "operator", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("sam", []string{"chat:2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:2", "operator", ""); err != nil {
		t.Fatal(err)
	}
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	approvals := testApprovals(t, servedTo(sessions))
	h := authzHubWithApprovals(t, st, approvals)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, runErr := runSessionShell(ctx, clitext.NewMessages(), testLanguage(), io.Discard, st, nil, approvals, sessions, "s1", "touch "+filepath.Join(dir, "x"))
		done <- runErr
	}()
	pending := onlyPending(t, approvals)

	alex := contracts.WithPrincipal(ctx, "chat:1")
	if _, err := h.authorize(alex, []string{"approve", "allow", pending.ID}); err == nil {
		t.Fatal("an operator linked to alex answered a shell approval of the session of sam")
	}
	sam := contracts.WithPrincipal(ctx, "chat:2")
	if _, err := h.authorize(sam, []string{"approve", "allow", pending.ID}); err != nil {
		t.Fatalf("an operator linked to sam was refused the shell approval of her session: %v", err)
	}
	if !approvals.Settle(pending.ID, approvaldesk.Answer{Scope: approvaldesk.Once}) {
		t.Fatal("the approval of sam's session was no longer waiting")
	}
	if err := <-done; err != nil {
		t.Fatalf("runSessionShell after the approval: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "x")); statErr != nil {
		t.Fatalf("the approved command did not run: %v", statErr)
	}
}
