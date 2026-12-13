package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	accessNameTakenEN = "herrscher: this session name is not available: choose another name"
	accessNameTakenFR = "herrscher : ce nom de session n'est pas disponible : choisissez-en un autre"
)

func assertNamesAbsent(t *testing.T, got string, names ...string) {
	t.Helper()
	for _, name := range names {
		if strings.Contains(got, name) {
			t.Fatalf("the refusal %q names %q", got, name)
		}
	}
}

func takenNameHub(t *testing.T, sessions ...state.Session) *hub {
	t.Helper()
	h := hubRunning(t, []string{"session", "create"}, func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, &manager.SessionExistsError{Name: "revue"}
	})
	for idx := range sessions {
		if err := h.st.AddSession(sessions[idx]); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func TestDispatchGivesAChatIdentityTheAccessReasonWithoutNames(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	linkedGateway(t, st, "viewer")
	h := chatHub(t, st, []string{"session", "send"})
	_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), []string{"session", "send", "--name=revue"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a viewer's slash command gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessNeedsRoleEN {
		t.Fatalf("reason = %q, want %q", got, accessNeedsRoleEN)
	}
	assertNamesAbsent(t, err.Error(), "revue", "sam", "alex", linkedChatIdentity)
	if got := contracts.NoticeOf(err).Code; got != contracts.CodeAccessRefused {
		t.Fatalf("the refusal notice is %v, want CodeAccessRefused", got)
	}
	if _, kept := errors.AsType[*accessDeniedError](err); !kept {
		t.Fatalf("the refusal lost its cause: %v", err)
	}
}

func TestDispatchGivesAChatIdentityTheReasonInTheLanguageOfTheSessionItNames(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam", Language: "fr"}}, nil)
	linkedGateway(t, st, "viewer")
	h := chatHub(t, st, []string{"session", "send"})
	_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), []string{"session", "send", "--name=revue"})
	if got := err.Error(); got != accessNeedsRoleFR {
		t.Fatalf("reason = %q, want the French reason of the named session %q", got, accessNeedsRoleFR)
	}
}

func TestDispatchKeepsTheFullTextOfADeviceRefusal(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	if _, err := st.SetRole("device:laptop", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	h := chatHub(t, st, []string{"session", "send"})
	ctx := withDevicePrincipal(contracts.WithPrincipal(context.Background(), linkedChatIdentity), authz.DevicePrincipal("laptop"))
	args := []string{"session", "send", "--name=revue"}
	_, full := h.authorize(ctx, args)
	if full == nil {
		t.Fatal("setup: the viewer device was admitted to send")
	}
	_, err := h.Dispatch(ctx, args)
	if errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a device refusal was converted to the chat reason: %v", err)
	}
	if err == nil || err.Error() != full.Error() {
		t.Fatalf("a device refusal = %v, want the full text %v", err, full)
	}
}

func TestRefusedDispatchKeepsTheErrorOfTheLocalCommandLine(t *testing.T) {
	st := authzState(t, nil, nil)
	h := chatHub(t, st, []string{"session", "send"})
	boom := &accessDeniedError{Reason: "the full text names revue and sam"}
	ctx := withLocalPrincipal(contracts.WithPrincipal(context.Background(), linkedChatIdentity))
	got := h.refusedDispatch(ctx, []string{"session", "send", "--name=revue"}, boom)
	if errors.Is(got, contracts.ErrAccessRefused) || !errors.Is(got, boom) {
		t.Fatalf("the local command line got %v, want its own error unchanged", got)
	}
}

func TestRefusedDispatchConvertsAnApprovalAddressedToAnotherPerson(t *testing.T) {
	st := authzState(t, nil, nil)
	h := chatHub(t, st, []string{"session", "pick"})
	ctx := contracts.WithPrincipal(context.Background(), linkedChatIdentity)
	err := h.refusedDispatch(ctx, []string{"session", "pick", "--name=revue", "--value=oui"}, &approvalPersonError{person: "sam"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("an approval addressed to another person gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessGenericEN {
		t.Fatalf("reason = %q, want %q", got, accessGenericEN)
	}
	assertNamesAbsent(t, err.Error(), "sam", "revue")
}

func TestCreateFromAChatIdentityOnANameHeldByAnotherPersonGivesTheNameTakenReason(t *testing.T) {
	h := takenNameHub(t, state.Session{Name: "revue", Person: "sam"})
	linkedGateway(t, h.st, "operator")
	_, err := h.Create(contracts.WithPrincipal(context.Background(), linkedChatIdentity), contracts.CreateSession{Name: "revue"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a taken name gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessNameTakenEN {
		t.Fatalf("reason = %q, want %q", got, accessNameTakenEN)
	}
	assertNamesAbsent(t, err.Error(), "revue", "sam", "alex", linkedChatIdentity)
	if _, kept := errors.AsType[*manager.SessionExistsError](err); !kept {
		t.Fatalf("the refusal lost its cause: %v", err)
	}
}

func TestCreateFromAnUnlinkedChatIdentityOnANameHeldByAnotherPersonGivesTheNameTakenReason(t *testing.T) {
	h := takenNameHub(t, state.Session{Name: "revue", Person: "sam"})
	_, err := h.Create(contracts.WithPrincipal(context.Background(), "chat:9"), contracts.CreateSession{Name: "revue"})
	if got := err.Error(); got != accessNameTakenEN {
		t.Fatalf("reason = %q, want %q", got, accessNameTakenEN)
	}
}

func TestCreateFromAChatIdentityOnANameTakenInItsOwnPersonKeepsTheNotice(t *testing.T) {
	h := takenNameHub(t, state.Session{Name: "revue", Person: "alex"})
	linkedGateway(t, h.st, "operator")
	_, err := h.Create(contracts.WithPrincipal(context.Background(), linkedChatIdentity), contracts.CreateSession{Name: "revue"})
	if errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a name of the same person was refused as taken by another: %v", err)
	}
	if got := contracts.NoticeOf(err).Code; got != contracts.CodeSessionExists {
		t.Fatalf("the notice is %v, want CodeSessionExists", got)
	}
}

func TestCreateFromADeviceOnANameHeldByAnotherPersonKeepsTheNotice(t *testing.T) {
	h := takenNameHub(t, state.Session{Name: "revue", Person: "sam"})
	if _, err := h.st.SetRole("device:laptop", "owner", ""); err != nil {
		t.Fatal(err)
	}
	_, err := h.Create(withDevicePrincipal(context.Background(), authz.DevicePrincipal("laptop")), contracts.CreateSession{Name: "revue"})
	if errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a device's taken name was converted: %v", err)
	}
	if got := contracts.NoticeOf(err).Code; got != contracts.CodeSessionExists {
		t.Fatalf("the notice is %v, want CodeSessionExists", got)
	}
}

func TestCreateFromAChatIdentityOnANameTakenInFrenchGivesTheFrenchReason(t *testing.T) {
	h := takenNameHub(t, state.Session{Name: "revue", Person: "sam", Language: "fr"})
	_, err := h.Create(contracts.WithPrincipal(context.Background(), "chat:9"), contracts.CreateSession{Name: "revue"})
	if got := err.Error(); got != accessNameTakenFR {
		t.Fatalf("reason = %q, want %q", got, accessNameTakenFR)
	}
}
