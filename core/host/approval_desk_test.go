package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type testDesk struct {
	*consent.Broker

	store    *state.State
	sessions *sessionTable
}

func newTestDesk(t *testing.T, change ...func(*approvaldesk.Needs)) (testDesk, *approvaldesk.Desk, *cli.Registry) {
	t.Helper()
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, append([]func(*approvaldesk.Needs){servedTo(sessionTab)}, change...)...)
	reg, st := approveReg(t, approvalTab, sessionTab)
	if err := st.AddApprovalRule("ask Bash(git push*)", approval.OriginManual); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	return testDesk{Broker: consentOver(st, approvalTab), store: st, sessions: sessionTab}, approvalTab, reg
}

func stubSeedDesk(t *testing.T) *consent.Broker {
	t.Helper()
	return consentOver(nil, testApprovals(t))
}

func consentOver(st *state.State, approvals *approvaldesk.Desk) *consent.Broker {
	return newConsent(clitext.NewMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, approvals)
}

func seedDesk(t *testing.T) *consent.Broker {
	t.Helper()
	desk, _, _ := newTestDesk(t)
	return desk.Broker
}

func TestApprovalDeskAskerReturnsTheOperatorsAllow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, approvalTab, reg := newTestDesk(t)
		answers := make(chan contracts.ApprovalAnswer, 1)
		go func() {
			answers <- desk.Asker("s1", consent.BridgeBound)(context.Background(), contracts.ApprovalRequest{ID: "req-1", Tool: "Bash", Subject: "git push"})
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if _, err := dispatchText(context.Background(), reg, []string{"approve", "allow", id}); err != nil {
			t.Fatalf("allow: %v", err)
		}
		answer := <-answers
		if answer.ID != "req-1" || !answer.Allowed() {
			t.Fatalf("answer %+v, want req-1 allowed", answer)
		}
	})
}

func TestApprovalDeskAskerReturnsTheOperatorsDeny(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, approvalTab, reg := newTestDesk(t)
		answers := make(chan contracts.ApprovalAnswer, 1)
		go func() {
			answers <- desk.Asker("s1", consent.BridgeBound)(context.Background(), contracts.ApprovalRequest{ID: "req-2", Tool: "Bash", Subject: "git push"})
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if _, err := dispatchText(context.Background(), reg, []string{"approve", "deny", id}); err != nil {
			t.Fatalf("deny: %v", err)
		}
		answer := <-answers
		if answer.ID != "req-2" || answer.Allowed() || answer.Decision != contracts.DecisionDeny {
			t.Fatalf("answer %+v, want req-2 denied", answer)
		}
	})
}

func TestApprovalDeskAskerDeniesWhenNobodyAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, _, _ := newTestDesk(t)
		answer := desk.Asker("s1", consent.BridgeBound)(context.Background(), contracts.ApprovalRequest{ID: "req-3", Tool: "Bash", Subject: "git push"})
		if answer.ID != "req-3" || answer.Allowed() {
			t.Fatalf("answer %+v, want req-3 refused after the wait", answer)
		}
	})
}

func TestApprovalDeskAskerDeniesWhenTheTurnIsCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, approvalTab, _ := newTestDesk(t)
		ctx, cancel := context.WithCancel(context.Background())
		answers := make(chan contracts.ApprovalAnswer, 1)
		go func() {
			answers <- desk.Asker("s1", consent.BridgeBound)(ctx, contracts.ApprovalRequest{ID: "req-4", Tool: "Bash", Subject: "git push"})
		}()
		awaitPending(t, approvalTab, 1)
		cancel()
		if answer := <-answers; answer.Allowed() {
			t.Fatalf("answer %+v, want refused once the turn is cancelled", answer)
		}
	})
}

func TestSeedBridgeBuildsItsBackendWithTheSessionAsker(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	seen := make(chan bool, 1)
	failure := errors.New("stop after the context was inspected")
	runtime := oneShotSeedRuntime{
		asked: desk.Broker,
		backend: func(ctx context.Context, _ state.Session) (contracts.Backend, error) {
			_, ok := contracts.ApprovalAskerFrom(ctx)
			seen <- ok
			return nil, failure
		},
	}
	bridgeErr := make(chan error, 1)
	runOneShotBridge(context.Background(), func() {}, state.Session{Person: authz.LocalPersonID, Name: "s1"}, nil, runtime, make(chan contracts.Event), make(chan contracts.Event, 1), bridgeErr)
	if !<-seen {
		t.Fatal("the backend was built without an approval asker in its context")
	}
	if err := <-bridgeErr; !errors.Is(err, failure) {
		t.Fatalf("bridge error %v, want the backend failure", err)
	}
}

func TestSeedWithoutADeskFailsBeforeItsBackendIsBuilt(t *testing.T) {
	built := false
	runtime := oneShotSeedRuntime{
		messages: clitext.NewMessages(),
		backend: func(context.Context, state.Session) (contracts.Backend, error) {
			built = true
			return nil, errors.New("stop")
		},
	}
	_, err := runOneShotSeedWithIDRuntime(context.Background(), state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "channel"}, "tâche", newTurnID(), nil, runtime)
	if !errors.Is(err, errSeedWithoutApprovalDesk) {
		t.Fatalf("error %v, want the seed without an approval desk", err)
	}
	if !strings.Contains(err.Error(), "approval desk") {
		t.Fatalf("error %q is not the localized refusal", err.Error())
	}
	if built {
		t.Fatal("a seed without an approval desk built its backend anyway")
	}
}

func TestLocalSeedWithoutADeskStillRunsItsBackend(t *testing.T) {
	built := false
	failure := errors.New("stop after the backend was asked for")
	runtime := oneShotSeedRuntime{
		localRun: true,
		persists: newPersistWrites(ignoreOverrun),
		messages: clitext.NewMessages(),
		backend: func(context.Context, state.Session) (contracts.Backend, error) {
			built = true
			return nil, failure
		},
	}
	_, err := runOneShotSeedWithIDRuntime(context.Background(), state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "channel"}, "tâche", newTurnID(), nil, runtime)
	if !built {
		t.Fatalf("the local seed never built its backend: %v", err)
	}
}

func TestApprovalDeskAskerKeepsTwoConcurrentRequestsApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, approvalTab, reg := newTestDesk(t)
		answers := make(chan contracts.ApprovalAnswer, 2)
		for _, id := range []string{"req-5", "req-6"} {
			go func() {
				answers <- desk.Asker("s1", consent.BridgeBound)(context.Background(), contracts.ApprovalRequest{ID: id, Tool: "Bash", Subject: "git push " + id})
			}()
		}
		for _, pending := range awaitPending(t, approvalTab, 2) {
			if _, err := dispatchText(context.Background(), reg, []string{"approve", "allow", pending.ID}); err != nil {
				t.Fatalf("allow %s: %v", pending.ID, err)
			}
		}
		seen := make(map[string]bool)
		for range 2 {
			answer := <-answers
			if !answer.Allowed() {
				t.Fatalf("answer %+v, want allowed", answer)
			}
			seen[answer.ID] = true
		}
		if !seen["req-5"] || !seen["req-6"] {
			t.Fatalf("answers went to %v, want each request answered once", seen)
		}
	})
}

func TestAOneShotSeedsApprovalIsPublishedUnderItsNameFromAskToAnswer(t *testing.T) {
	desk, approvalTab, _ := newTestDesk(t)
	events := make(chan contracts.Event, 8)
	failure := errors.New("stop after the approval was settled")
	runtime := oneShotSeedRuntime{
		asked:    desk.Broker,
		sessions: desk.sessions,
		messages: clitext.NewMessages(),
		warnings: io.Discard,
		persists: newPersistWrites(ignoreOverrun),
		publish: func(session string, event contracts.Event) {
			if session == "seed" && strings.HasPrefix(event.T, "approval") {
				events <- event
			}
		},
		backend: func(ctx context.Context, _ state.Session) (contracts.Backend, error) {
			asker, ok := contracts.ApprovalAskerFrom(ctx)
			if !ok {
				return nil, errors.New("the seed backend has no asker")
			}
			asker(ctx, contracts.ApprovalRequest{ID: "req-seed", Tool: "Bash", Subject: "git push"})
			return nil, failure
		},
	}
	done := make(chan error, 1)
	go func() {
		_, err := runOneShotSeedWithIDRuntime(context.Background(), state.Session{Person: authz.LocalPersonID, Name: "seed", ChannelID: "channel"}, "tâche", newTurnID(), nil, runtime)
		done <- err
	}()
	pending := awaitPendingLive(t, approvalTab, 1)
	if !answerApproval(approvalTab, pending[0].ID, approval.Allow) {
		t.Fatal("the question vanished before the operator answered")
	}
	select {
	case runErr := <-done:
		if !errors.Is(runErr, failure) {
			t.Fatalf("the one-shot seed ended with %v, want the backend failure", runErr)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the one-shot seed did not end after its approval was answered")
	}

	opened := awaitOneShotEvent(t, events)
	if opened.T != eventwire.EventApproval || opened.Value != pending[0].ID {
		t.Fatalf("the one-shot approval event = %+v, want approval %s on seed", opened, pending[0].ID)
	}
	if subject := awaitOneShotEvent(t, events); subject.T != eventwire.EventApprovalSubject {
		t.Fatalf("the second one-shot event = %+v, want the subject", subject)
	}
	answer := awaitOneShotEvent(t, events)
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending[0].ID || answer.Text != approval.Allow.String() {
		t.Fatalf("the last one-shot event = %+v, want allow for %s", answer, pending[0].ID)
	}
}

func awaitOneShotEvent(t *testing.T, events <-chan contracts.Event) contracts.Event {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(5 * time.Second):
		t.Fatal("no approval event reached the one-shot stream")
		return contracts.Event{}
	}
}
