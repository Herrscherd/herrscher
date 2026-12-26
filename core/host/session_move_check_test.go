package host

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type checkReply struct {
	JSON map[string]any
	Text string
}

func runMoveCheck(t *testing.T, ctx context.Context, f *moveFixture, wait bool) checkReply {
	t.Helper()
	input := moveInput("alpha", "spare")
	input.Args[paramMoveCheck] = "true"
	if wait {
		input.Args[paramMoveWait] = "true"
	}
	result, err := f.deps.check(ctx, input)
	if err != nil {
		t.Fatalf("check = %v", err)
	}
	encoded, err := json.Marshal(result.Data())
	if err != nil {
		t.Fatal(err)
	}
	var reply checkReply
	if err := json.Unmarshal(encoded, &reply.JSON); err != nil {
		t.Fatal(err)
	}
	renderer, ok := result.Data().(interface {
		RenderText(*clitext.Messages, i18n.Language) (string, error)
	})
	if !ok {
		t.Fatalf("check result %T has no text form", result.Data())
	}
	reply.Text, err = renderer.RenderText(clitext.NewMessages(), i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func TestMoveCheckRefusesWhatTheMoveRefusesAndMovesNothing(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(f *moveFixture)
		reason clitext.Key
	}{
		{
			name:   "busy",
			setup:  func(f *moveFixture) { f.deps.claim = func(string) (func(), bool) { return nil, false } },
			reason: clitext.HostFaultMoveBusy,
		},
		{
			name: "full",
			setup: func(f *moveFixture) {
				f.deps.reserve = func(context.Context, string) (*state.HostSlot, error) { return nil, fleet.ErrFull }
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
			tt.setup(f)
			reply := runMoveCheck(t, WithLocalOperator(t.Context()), f, false)
			if reply.JSON["possible"] != false {
				t.Fatalf("possible = %v, want false", reply.JSON["possible"])
			}
			if reply.JSON["afterTurn"] != false {
				t.Fatalf("afterTurn = %v, want false", reply.JSON["afterTurn"])
			}
			if tt.reason != "" && reply.JSON["reason"] != string(tt.reason) {
				t.Fatalf("reason = %v, want %q", reply.JSON["reason"], tt.reason)
			}
			message, _ := reply.JSON["message"].(string)
			if message == "" || reply.Text != message {
				t.Fatalf("message = %q, text = %q: the refusal must be rendered in both forms", message, reply.Text)
			}
			if calls := f.log.snapshot(); len(calls) != 0 || len(f.restart) != 0 {
				t.Fatalf("a check touched the session: calls %v, restarts %v", calls, f.restart)
			}
			if sess, _ := f.st.FindSession("alpha"); sess.Host != "" {
				t.Fatalf("a check changed the host to %q", sess.Host)
			}
		})
	}
}

func TestMoveCheckOfAPossibleMoveChangesNothing(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	reply := runMoveCheck(t, WithLocalOperator(t.Context()), f, false)
	if reply.JSON["possible"] != true || reply.JSON["afterTurn"] != false {
		t.Fatalf("reply = %v, want a possible move that runs now", reply.JSON)
	}
	if _, present := reply.JSON["message"]; present {
		t.Fatalf("a possible move carries no refusal message: %v", reply.JSON)
	}
	if calls := f.log.snapshot(); len(calls) != 0 || len(f.restart) != 0 {
		t.Fatalf("a check touched the session: calls %v, restarts %v", calls, f.restart)
	}
	if sess, _ := f.st.FindSession("alpha"); sess.Host != "" {
		t.Fatalf("a check changed the host to %q", sess.Host)
	}
}

func TestMoveCheckOfABusySessionWithWaitIsAfterTheTurn(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.claim = func(string) (func(), bool) { return nil, false }
	reply := runMoveCheck(t, WithLocalOperator(t.Context()), f, true)
	if reply.JSON["possible"] != true || reply.JSON["afterTurn"] != true {
		t.Fatalf("reply = %v, want a move possible after the turn", reply.JSON)
	}
	if _, present := reply.JSON["reason"]; present {
		t.Fatalf("a move that waits for the turn is not refused: %v", reply.JSON)
	}
	if !strings.Contains(reply.Text, "when this turn ends") {
		t.Fatalf("text = %q, want the check wording, not the wording of a move that runs", reply.Text)
	}
}

func TestMoveCheckOfASelfMoveIsAfterTheTurn(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal, Session: "alpha"})
	reply := runMoveCheck(t, ctx, f, false)
	if reply.JSON["possible"] != true || reply.JSON["afterTurn"] != true {
		t.Fatalf("reply = %v, want a self-move possible after the turn", reply.JSON)
	}
	if calls := f.log.snapshot(); len(calls) != 0 {
		t.Fatalf("a check touched the session: calls %v", calls)
	}
}

func TestMoveCheckReportsAWaitingApproval(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.awaiting = func(session string) bool { return session == "alpha" }
	reply := runMoveCheck(t, WithLocalOperator(t.Context()), f, false)
	if reply.JSON["pendingApproval"] != true {
		t.Fatalf("reply = %v, want pendingApproval", reply.JSON)
	}
}

func TestMoveCheckOfAnUnauthorizedCallerReadsNothingOfTheSession(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.awaiting = func(string) bool { return true }
	governProject(t, f.st, "demo")
	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: "chat:2"})
	reply := runMoveCheck(t, ctx, f, false)
	if reply.JSON["possible"] != false || reply.JSON["reason"] == nil {
		t.Fatalf("reply = %v, want a refusal for the caller", reply.JSON)
	}
	if _, present := reply.JSON["pendingApproval"]; present {
		t.Fatalf("an unauthorized caller learned of a waiting approval: %v", reply.JSON)
	}
	if _, present := reply.JSON["uncommitted"]; present {
		t.Fatalf("an unauthorized caller learned of the uncommitted files: %v", reply.JSON)
	}
}

func governProject(t *testing.T, st *state.State, name string) {
	t.Helper()
	for _, person := range []organisation.Person{{ID: "sam", Identities: []string{"chat:1"}}, {ID: "lea", Identities: []string{"chat:2"}}} {
		if err := st.AddPerson(person); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddProjectMember(name, "sam", projects.RoleAdmin, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectMember(name, "lea", projects.RoleRead, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
}
