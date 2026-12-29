package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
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
	h := hubRunning(t, []string{"session", "create"}, func(context.Context, command.Input) (contracts.Result, error) {
		return contracts.Result{}, &lifecycle.ExistsError{Name: "revue"}
	})
	for idx := range sessions {
		if err := h.st.AddSessionInSlot(sessions[idx], nil); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func TestDispatchGivesAChatIdentityTheAccessReasonWithoutNames(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	linkedGateway(t, st, "viewer")
	h := authzHub(t, st, []string{"session", "send"})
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
	if _, kept := errors.AsType[*admission.DeniedError](err); !kept {
		t.Fatalf("the refusal lost its cause: %v", err)
	}
}

func TestDispatchGivesAChatIdentityTheReasonInTheLanguageOfTheSessionItNames(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam", Language: "fr"}}, nil)
	linkedGateway(t, st, "viewer")
	h := authzHub(t, st, []string{"session", "send"})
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
	h := authzHub(t, st, []string{"session", "send"})
	ctx := authz.WithPrincipal(contracts.WithPrincipal(context.Background(), linkedChatIdentity), authz.DevicePrincipal("laptop"))
	args := []string{"session", "send", "--name=revue"}
	_, full := h.door.authorize(ctx, args)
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
	h := authzHub(t, st, []string{"session", "send"})
	boom := &admission.DeniedError{Reason: "the full text names revue and sam"}
	ctx := WithLocalOperator(contracts.WithPrincipal(context.Background(), linkedChatIdentity))
	got := h.door.refusedDispatch(ctx, []string{"session", "send", "--name=revue"}, boom)
	if errors.Is(got, contracts.ErrAccessRefused) || !errors.Is(got, boom) {
		t.Fatalf("the local command line got %v, want its own error unchanged", got)
	}
}

func TestRefusedDispatchConvertsAnApprovalAddressedToAnotherPerson(t *testing.T) {
	st := authzState(t, nil, nil)
	h := authzHub(t, st, []string{"session", "pick"})
	ctx := contracts.WithPrincipal(context.Background(), linkedChatIdentity)
	err := h.door.refusedDispatch(ctx, []string{"session", "pick", "--name=revue", "--value=oui"}, &admission.PersonError{Person: "sam"})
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
	_, err := h.Create(contracts.WithPrincipal(context.Background(), linkedChatIdentity), gateway.CreateSession{Name: "revue"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a taken name gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessNameTakenEN {
		t.Fatalf("reason = %q, want %q", got, accessNameTakenEN)
	}
	assertNamesAbsent(t, err.Error(), "revue", "sam", "alex", linkedChatIdentity)
	if _, kept := errors.AsType[*lifecycle.ExistsError](err); !kept {
		t.Fatalf("the refusal lost its cause: %v", err)
	}
}

func TestCreateFromAnUnlinkedChatIdentityOnANameHeldByAnotherPersonGivesTheNameTakenReason(t *testing.T) {
	h := takenNameHub(t, state.Session{Name: "revue", Person: "sam"})
	_, err := h.Create(contracts.WithPrincipal(context.Background(), "chat:9"), gateway.CreateSession{Name: "revue"})
	if got := err.Error(); got != accessNameTakenEN {
		t.Fatalf("reason = %q, want %q", got, accessNameTakenEN)
	}
}

func TestCreateFromAChatIdentityOnANameTakenInItsOwnPersonKeepsTheNotice(t *testing.T) {
	h := takenNameHub(t, state.Session{Name: "revue", Person: "alex"})
	linkedGateway(t, h.st, "operator")
	_, err := h.Create(contracts.WithPrincipal(context.Background(), linkedChatIdentity), gateway.CreateSession{Name: "revue"})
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
	_, err := h.Create(authz.WithPrincipal(context.Background(), authz.DevicePrincipal("laptop")), gateway.CreateSession{Name: "revue"})
	if errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a device's taken name was converted: %v", err)
	}
	if got := contracts.NoticeOf(err).Code; got != contracts.CodeSessionExists {
		t.Fatalf("the notice is %v, want CodeSessionExists", got)
	}
}

func TestCreateFromAChatIdentityOnANameTakenInFrenchGivesTheFrenchReason(t *testing.T) {
	h := takenNameHub(t, state.Session{Name: "revue", Person: "sam", Language: "fr"})
	_, err := h.Create(contracts.WithPrincipal(context.Background(), "chat:9"), gateway.CreateSession{Name: "revue"})
	if got := err.Error(); got != accessNameTakenFR {
		t.Fatalf("reason = %q, want %q", got, accessNameTakenFR)
	}
}

func linkDeviceToPerson(t *testing.T, st *state.State, device string) {
	t.Helper()
	if err := st.AddPerson(organisation.Person{ID: "alex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("alex", []string{"device:" + device}); err != nil {
		t.Fatal(err)
	}
}

func viewerDeviceHub(t *testing.T) (*hub, context.Context) {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	linkDeviceToPerson(t, st, "laptop")
	if _, err := st.SetRole("device:laptop", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	ctx := authz.WithPrincipal(contracts.WithPrincipal(context.Background(), linkedChatIdentity), authz.DevicePrincipal("laptop"))
	return authzHub(t, st, []string{"session", "send"}), ctx
}

func TestSendFromADeviceKeepsTheFullTextOfARefusal(t *testing.T) {
	h, ctx := viewerDeviceHub(t)
	_, full := h.door.admitSpeaker(ctx, "send", "revue")
	if full == nil {
		t.Fatal("setup: the viewer device was admitted to send")
	}
	err := h.Send(ctx, "revue", gateway.Inbound{})
	if err == nil || errors.Is(err, contracts.ErrAccessRefused) || err.Error() != full.Error() {
		t.Fatalf("a device's refused send = %v, want the full text %v", err, full)
	}
}

func TestCreateFromADeviceKeepsTheFullTextOfARefusal(t *testing.T) {
	h := takenNameHub(t)
	linkDeviceToPerson(t, h.st, "laptop")
	if _, err := h.st.SetRole("device:laptop", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	ctx := authz.WithPrincipal(context.Background(), authz.DevicePrincipal("laptop"))
	_, full := h.door.admitSpeaker(ctx, "create", "revue")
	if full == nil {
		t.Fatal("setup: the viewer device was admitted to create")
	}
	_, err := h.Create(ctx, gateway.CreateSession{Name: "revue"})
	if err == nil || errors.Is(err, contracts.ErrAccessRefused) || err.Error() != full.Error() {
		t.Fatalf("a device's refused create = %v, want the full text %v", err, full)
	}
}

func TestAccessRefusedConvertsOnlyForAChatPrincipal(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	linkedGateway(t, st, "viewer")
	h := authzHub(t, st)
	refusal := &admission.DeniedError{Refusal: authz.Refusal{Kind: authz.RefusalNeedsRole, Session: "revue", Principal: linkedChatIdentity}}
	chat := contracts.WithPrincipal(context.Background(), linkedChatIdentity)
	cases := []struct {
		name      string
		principal func(context.Context) context.Context
		converted bool
	}{
		{name: "a chat identity", principal: func(ctx context.Context) context.Context { return ctx }, converted: true},
		{name: "a device", principal: func(ctx context.Context) context.Context {
			return authz.WithPrincipal(ctx, authz.DevicePrincipal("laptop"))
		}},
		{name: "the local command line", principal: WithLocalOperator},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := h.door.accessRefused(tc.principal(chat), "revue", refusal)
			if errors.Is(got, contracts.ErrAccessRefused) != tc.converted {
				t.Fatalf("converted = %v, want %v: %v", !tc.converted, tc.converted, got)
			}
			if !errors.Is(got, refusal) {
				t.Fatalf("the refusal lost its cause: %v", got)
			}
		})
	}
}

func TestRefusedTakenNameReturnsAnAlreadyConvertedRefusalUnchanged(t *testing.T) {
	h := takenNameHub(t, state.Session{Name: "revue", Person: "sam"})
	ctx := contracts.WithPrincipal(context.Background(), linkedChatIdentity)
	taken := &lifecycle.ExistsError{Name: "revue"}
	once := &cli.AccessRefusedError{Reason: accessNameTakenEN, Cause: taken}
	got := h.door.refusedTakenName(ctx, once)
	converted, ok := errors.AsType[*cli.AccessRefusedError](got)
	if !ok {
		t.Fatalf("the refusal came back as %v, want the converted refusal", got)
	}
	if nested, twice := errors.AsType[*cli.AccessRefusedError](converted.Cause); twice {
		t.Fatalf("the refusal was converted again and wraps %v", nested)
	}
	if !errors.Is(converted, taken) {
		t.Fatalf("the refusal lost its cause %v: %v", taken, converted)
	}
	if got.Error() != accessNameTakenEN {
		t.Fatalf("reason = %q, want %q", got.Error(), accessNameTakenEN)
	}
}
