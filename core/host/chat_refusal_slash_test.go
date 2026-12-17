package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func managerChatHub(t *testing.T, st *state.State) *hub {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	handler := manager.NewHandler(clitext.NewMessages(), nil, nil, nil, nil, nil, agent.NewStore(t.TempDir()), st, "banyan", t.TempDir(), nil, nil, nil)
	if err := registerVerbs(reg, mustCmds(handler.Commands())...); err != nil {
		t.Fatal(err)
	}
	return testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
}

func unroledGateway(t *testing.T, st *state.State) {
	t.Helper()
	if err := st.AddPerson(state.Person{ID: "alex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("alex", []string{linkedChatIdentity}); err != nil {
		t.Fatal(err)
	}
}

func assertNoRoleNames(t *testing.T, got string) {
	t.Helper()
	for _, role := range []string{"owner", "local"} {
		if strings.Contains(got, role) {
			t.Fatalf("the refusal %q names the role %q", got, role)
		}
	}
}

func TestSlashCreateOnANameHeldByAnotherPersonGivesTheNameTakenReason(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	linkedGateway(t, st, "operator")
	h := managerChatHub(t, st)
	_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), []string{"session", "create", "--name=revue"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a slash create on a taken name gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessNameTakenEN {
		t.Fatalf("reason = %q, want %q", got, accessNameTakenEN)
	}
	assertNamesAbsent(t, err.Error(), "revue", "sam", "alex", linkedChatIdentity)
	if _, kept := errors.AsType[*manager.SessionExistsError](err); !kept {
		t.Fatalf("the refusal lost its cause: %v", err)
	}
}

func TestSlashCreateOnANameHeldByAnotherPersonGivesTheFrenchReasonOfThatSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam", Language: "fr"}}, nil)
	linkedGateway(t, st, "operator")
	h := managerChatHub(t, st)
	_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), []string{"session", "create", "--name=revue"})
	if got := err.Error(); got != accessNameTakenFR {
		t.Fatalf("reason = %q, want the French reason of the taken session %q", got, accessNameTakenFR)
	}
}

func TestSlashCreateOnANameHeldByTheSamePersonKeepsTheNotice(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "alex"}}, nil)
	linkedGateway(t, st, "operator")
	h := managerChatHub(t, st)
	_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), []string{"session", "create", "--name=revue"})
	if errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a name of the same person was refused as taken by another: %v", err)
	}
	if got := contracts.NoticeOf(err).Code; got != contracts.CodeSessionExists {
		t.Fatalf("the notice is %v, want CodeSessionExists", got)
	}
}

func TestSlashRenameOnANameHeldByAnotherPersonGivesTheNameTakenReason(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "avant", Person: "alex"}, {Name: "revue", Person: "sam"}}, nil)
	linkedGateway(t, st, "owner")
	h := managerChatHub(t, st)
	_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), []string{"session", "rename", "--name=avant", "--to=revue"})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a slash rename on a taken name gave %v, want ErrAccessRefused", err)
	}
	if got := err.Error(); got != accessNameTakenEN {
		t.Fatalf("reason = %q, want %q", got, accessNameTakenEN)
	}
	assertNamesAbsent(t, err.Error(), "avant", "revue", "sam", "alex", linkedChatIdentity)
	if _, still := st.FindSession("avant"); !still {
		t.Fatal("the refused rename moved the session")
	}
}

func TestSlashRenameOnANameHeldByTheSamePersonKeepsTheNotice(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "avant", Person: "alex"}, {Name: "revue", Person: "alex"}}, nil)
	linkedGateway(t, st, "owner")
	h := managerChatHub(t, st)
	_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), []string{"session", "rename", "--name=avant", "--to=revue"})
	if errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a name of the same person was refused as taken by another: %v", err)
	}
	if got := contracts.NoticeOf(err).Code; got != contracts.CodeSessionExists {
		t.Fatalf("the notice is %v, want CodeSessionExists", got)
	}
}

func TestRoleRefusalsOfAChatIdentityWithoutRoleNameNoRole(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"device", "list"}, accessNeedsRoleEN},
		{[]string{"person", "list"}, accessNeedsRoleEN},
		{[]string{"connection", "list"}, accessNeedsRoleEN},
		{[]string{"role", "grant"}, accessGenericEN},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
			unroledGateway(t, st)
			h := chatHub(t, st, tc.args)
			_, err := h.Dispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), tc.args)
			if !errors.Is(err, contracts.ErrAccessRefused) {
				t.Fatalf("the refusal gave %v, want ErrAccessRefused", err)
			}
			if got := err.Error(); got != tc.want {
				t.Fatalf("reason = %q, want %q", got, tc.want)
			}
			assertNamesAbsent(t, err.Error(), "revue", "sam", "alex", linkedChatIdentity)
			assertNoRoleNames(t, err.Error())
		})
	}
}

func TestDeviceRefusalKeepsTheFullTextOutsideChats(t *testing.T) {
	st := authzState(t, nil, nil)
	h := chatHub(t, st, []string{"device", "list"})
	args := []string{"device", "list"}
	ctx := withDevicePrincipal(contracts.WithPrincipal(context.Background(), linkedChatIdentity), authz.DevicePrincipal("laptop"))
	_, full := h.authorize(ctx, args)
	if full == nil {
		t.Fatal("setup: the device was admitted to device list")
	}
	_, err := h.Dispatch(ctx, args)
	if errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("a device refusal was converted to the chat reason: %v", err)
	}
	if err == nil || err.Error() != full.Error() {
		t.Fatalf("a device refusal = %v, want the full text %v", err, full)
	}
}

func TestRoleRefusalsKeepTheirErrorOutsideChats(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	h := chatHub(t, st, []string{"session", "pick"})
	args := []string{"session", "pick", "--name=revue", "--value=oui"}
	chat := contracts.WithPrincipal(context.Background(), linkedChatIdentity)
	for _, group := range [][]error{needsRoleRefusals(), ownerOrLocalRefusals()} {
		for _, sentinel := range group {
			for _, ctx := range []context.Context{
				withDevicePrincipal(chat, authz.DevicePrincipal("laptop")),
				WithLocalOperator(chat),
			} {
				got := h.refusedDispatch(ctx, args, sentinel)
				if !errors.Is(got, sentinel) || errors.Is(got, contracts.ErrAccessRefused) {
					t.Fatalf("a refusal outside chats gave %v, want its own error %v", got, sentinel)
				}
			}
		}
	}
}

func TestAnswerRefusalsReachTheChatWithoutRoleNames(t *testing.T) {
	cases := []struct {
		sentinel error
		want     string
	}{
		{errScopedAnswerRole, accessNeedsRoleEN},
		{errHumanAnswerRole, accessGenericEN},
	}
	for _, tc := range cases {
		st := authzState(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
		linkedGateway(t, st, "viewer")
		h := chatHub(t, st, []string{"session", "pick"})
		err := h.refusedDispatch(contracts.WithPrincipal(context.Background(), linkedChatIdentity), []string{"session", "pick", "--name=revue", "--value=oui"}, tc.sentinel)
		if !errors.Is(err, contracts.ErrAccessRefused) {
			t.Fatalf("%v gave %v, want ErrAccessRefused", tc.sentinel, err)
		}
		if got := err.Error(); got != tc.want {
			t.Fatalf("%v: reason = %q, want %q", tc.sentinel, got, tc.want)
		}
		assertNamesAbsent(t, err.Error(), "revue", "sam", "alex", linkedChatIdentity)
		assertNoRoleNames(t, err.Error())
		if !errors.Is(err, tc.sentinel) {
			t.Fatalf("the refusal lost its cause %v: %v", tc.sentinel, err)
		}
	}
}
