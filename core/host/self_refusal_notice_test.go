package host

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

const (
	refusedVerb   = "session send"
	refusedSecret = "SECRET-ARG"
)

type refusedOutcome struct {
	decision approval.Decision
	cause    denial
}

type refusedNoticeCase struct {
	name  string
	cause func(*testing.T, *approvaldesk.Desk, *sessionTable) denial
	want  string
}

func refusedNoticeCases() []refusedNoticeCase {
	return []refusedNoticeCase{
		{
			name: "timeout",
			cause: func(t *testing.T, approvals *approvaldesk.Desk, sessions *sessionTable) denial {
				t.Helper()
				return refusalCause(t, approvals, sessions, askPolicy(), approval.ModeAsk, 20*time.Millisecond)
			},
			want: "personne n'a répondu dans 20ms, donc session send est refusé",
		},
		{
			name: "policy",
			cause: func(t *testing.T, approvals *approvaldesk.Desk, sessions *sessionTable) denial {
				t.Helper()
				return refusalCause(t, approvals, sessions, approval.Policy{{Decision: approval.Deny, Tool: "*", Pattern: ""}}, approval.ModeAsk, time.Minute)
			},
			want: "session send a été refusé par la politique",
		},
		{
			name: "plan",
			cause: func(t *testing.T, approvals *approvaldesk.Desk, sessions *sessionTable) denial {
				t.Helper()
				return refusalCause(t, approvals, sessions, askPolicy(), approval.ModePlan, time.Minute)
			},
			want: "session send a été refusé : cette session est en mode plan, qui ne fait que lire ; écrivez le plan, l'opérateur le valide avant toute écriture",
		},
		{
			name: "fleet",
			cause: func(t *testing.T, approvals *approvaldesk.Desk, sessions *sessionTable) denial {
				t.Helper()
				for i := range maxPendingApprovals {
					id := strconv.Itoa(i)
					approvals.m[id] = &pendingApproval{id: id, session: "autre", answer: make(chan approvalVerdict, 1)}
				}
				return refusalCause(t, approvals, sessions, askPolicy(), approval.ModeAsk, time.Minute)
			},
			want: fmt.Sprintf("session send a été refusé : %d appels d'outils de la flotte sont déjà en attente d'un humain, c'est la limite ; chaque réponse libère une place", maxPendingApprovals),
		},
		{
			name: "operator without a reason",
			cause: func(t *testing.T, approvals *approvaldesk.Desk, sessions *sessionTable) denial {
				t.Helper()
				return settleByOperator(t, approvals, sessions, "")
			},
			want: "session send a été refusé par l'opérateur",
		},
		{
			name: "operator with a reason",
			cause: func(t *testing.T, approvals *approvaldesk.Desk, sessions *sessionTable) denial {
				t.Helper()
				return settleByOperator(t, approvals, sessions, "utilise make clean")
			},
			want: "session send a été refusé par l'opérateur : utilise make clean",
		},
	}
}

func TestTheRefusedNoticeNamesOnlyTheVerbAndItsCause(t *testing.T) {
	for _, tc := range refusedNoticeCases() {
		t.Run(tc.name, func(t *testing.T) {
			approvals := frenchApprovalTable()
			sessions := newSessionTable(clitext.NewMessages(), nil, nil)
			notice := selfToolsRefusedNotice(approvals, tc.cause(t, approvals, sessions), refusedVerb)
			assertRefusedNotice(t, notice, tc.want)
		})
	}
}

func TestTheAgentStillGetsTheFullReasonWithItsSubject(t *testing.T) {
	approvals := frenchApprovalTable()
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	subject := "sudo " + refusedSecret
	pol := approval.Policy{{Decision: approval.Deny, Tool: "Bash", Pattern: "sudo*"}}
	decision, cause := decideApproval(context.Background(), approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: subject}, pol, approval.ModeAsk, time.Minute, 0)
	if decision != approval.Deny {
		t.Fatalf("decision %q, want deny", decision)
	}
	want := "herrscher : Bash(sudo " + refusedSecret + ") a été refusé par la politique"
	if got := approvals.denialText(cause, describeRequest(approval.Request{Tool: "Bash", Subject: subject})); got != want {
		t.Fatalf("reason %q, want %q", got, want)
	}
}

func assertRefusedNotice(t *testing.T, notice contracts.Notice, want string) {
	t.Helper()
	if notice.Code != contracts.CodeSelfToolsRefused {
		t.Fatalf("code %v, want the self tools refusal", notice.Code)
	}
	if len(notice.Args) != 2 {
		t.Fatalf("notice carries %d arguments, want the verb and the cause only", len(notice.Args))
	}
	if got := noticeArg(t, notice, clitext.ParamSubject); got != refusedVerb {
		t.Fatalf("subject %q, want %q", got, refusedVerb)
	}
	if got := noticeArg(t, notice, clitext.ParamDetail); got != want {
		t.Fatalf("detail %q, want %q", got, want)
	}
	for _, arg := range notice.Args {
		if value := fmt.Sprint(arg.Value()); strings.Contains(value, refusedSecret) {
			t.Fatalf("argument %s carries the arguments of the call: %q", arg.Name(), value)
		}
	}
}

func refusalCause(t *testing.T, approvals *approvaldesk.Desk, sessions *sessionTable, pol approval.Policy, mode approval.Mode, wait time.Duration) denial {
	t.Helper()
	decision, cause := decideApproval(context.Background(), approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "session send alpha " + refusedSecret}, pol, mode, wait, 0)
	if decision != approval.Deny {
		t.Fatalf("decision %q, want deny", decision)
	}
	return cause
}

func settleByOperator(t *testing.T, approvals *approvaldesk.Desk, sessions *sessionTable, reason string) denial {
	t.Helper()
	out := make(chan refusedOutcome, 1)
	go func() {
		decision, cause := decideApproval(context.Background(), approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "session send alpha " + refusedSecret}, askPolicy(), approval.ModeAsk, time.Minute, 0)
		out <- refusedOutcome{decision: decision, cause: cause}
	}()
	pending := onlyPending(t, approvals)
	value := approvalPickPrefix + pending.ID + ":deny"
	if reason != "" {
		value += ":" + reason
	}
	if handled, err := answerApprovalPick(clitext.NewMessages(), approvals, "s1", value); err != nil || !handled {
		t.Fatal("the operator's pick was not taken")
	}
	select {
	case got := <-out:
		if got.decision != approval.Deny {
			t.Fatalf("decision %q, want deny", got.decision)
		}
		return got.cause
	case <-time.After(5 * time.Second):
		t.Fatal("the approval never settled")
		return denial{}
	}
}

func noticeArg(t *testing.T, notice contracts.Notice, name string) string {
	t.Helper()
	for _, arg := range notice.Args {
		if arg.Name() != name {
			continue
		}
		if value, ok := arg.Value().(string); ok {
			return value
		}
		t.Fatalf("argument %s is not text", name)
	}
	t.Fatalf("the notice has no %s argument", name)
	return ""
}

func TestTheRefusedCauseDropsTheHostHeadTheGatewayAlreadyWrites(t *testing.T) {
	for text, want := range map[string]string{
		"herrscher: nobody answered within 1s, so session send was denied": "nobody answered within 1s, so session send was denied",
		"herrscher : session send a été refusé par la politique":           "session send a été refusé par la politique",
		"session send was denied by policy":                                "session send was denied by policy",
	} {
		if got := withoutHostHead(text); got != want {
			t.Fatalf("withoutHostHead(%q) = %q, want %q", text, got, want)
		}
	}
}
