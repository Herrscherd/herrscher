package host

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func linkedHub(t *testing.T, sessions []state.Session, roles map[string]string) (*hub, *state.State) {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	for idx := range sessions {
		if err := st.AddSession(sessions[idx]); err != nil {
			t.Fatal(err)
		}
	}
	return authzHub(t, st, []string{"session", "send"}, []string{"person", "add"}, []string{"person", "link"}, []string{"host", "rm"}), st
}

func TestAGatewayIdentityLinkedToAlexCannotActForSam(t *testing.T) {
	h, st := linkedHub(t, []state.Session{{Name: "revue", Person: "sam"}, {Name: "alexs", Person: "alex"}}, nil)
	for _, person := range []string{"sam", "alex"} {
		if err := st.AddPerson(state.Person{ID: person}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.LinkIdentities("alex", []string{"discord:1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("discord:1", "operator", ""); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "discord:1")
	if _, err := h.authorize(ctx, []string{"session", "send", "revue"}); err == nil {
		t.Fatal("an identity linked to alex acted for sam")
	}
	if _, err := h.authorize(ctx, []string{"session", "send", "alexs"}); err != nil {
		t.Fatalf("an identity linked to alex was refused on alex's own session: %v", err)
	}
}

func TestAnUnlinkedGatewayIdentityIsRefusedOnceRolesExist(t *testing.T) {
	h, st := linkedHub(t, nil, nil)
	if _, err := st.SetRole("chat:9", "operator", ""); err != nil {
		t.Fatal(err)
	}
	_, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:9"), []string{"host", "rm"})
	if !errors.Is(err, errIdentityUnlinked) {
		t.Fatalf("an unlinked identity gave %v, want errIdentityUnlinked", err)
	}
}

func TestAnUnlinkedDeviceIsRefusedOnceRolesExist(t *testing.T) {
	h, st := linkedHub(t, []state.Session{{Name: "revue", Person: "sam"}}, nil)
	if _, err := st.SetRole("chat:2", "operator", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("device:laptop", "operator", ""); err != nil {
		t.Fatal(err)
	}
	ctx := withDevicePrincipal(context.Background(), authz.DevicePrincipal("laptop"))
	_, err := h.authorize(ctx, []string{"session", "send", "revue"})
	if !errors.Is(err, errIdentityUnlinked) {
		t.Fatalf("an unlinked operator device gave %v on sam's session, want errIdentityUnlinked", err)
	}
}

func TestADeviceLinkedToAlexCannotActForSam(t *testing.T) {
	h, st := linkedHub(t, []state.Session{{Name: "revue", Person: "sam"}, {Name: "alexs", Person: "alex"}}, nil)
	for _, person := range []string{"sam", "alex"} {
		if err := st.AddPerson(state.Person{ID: person}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.LinkIdentities("alex", []string{"device:laptop"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("device:laptop", "operator", ""); err != nil {
		t.Fatal(err)
	}
	ctx := withDevicePrincipal(context.Background(), authz.DevicePrincipal("laptop"))
	if _, err := h.authorize(ctx, []string{"session", "send", "revue"}); err == nil {
		t.Fatal("a device linked to alex acted for sam")
	}
	if _, err := h.authorize(ctx, []string{"session", "send", "alexs"}); err != nil {
		t.Fatalf("a device linked to alex was refused on alex's own session: %v", err)
	}
}

func TestWithNoRoleAnUnlinkedGatewayIdentityIsRefusedWithItsRemedy(t *testing.T) {
	h, _ := linkedHub(t, nil, nil)
	ctx := contracts.WithPrincipal(context.Background(), "chat:9")
	if _, err := h.authorize(ctx, []string{"person", "link", "local", "discord:9"}); !errors.Is(err, errIdentityUnlinked) {
		t.Fatalf("an unlinked identity linked a person with no role granted: %v", err)
	}
	if _, err := h.authorize(ctx, []string{"host", "rm", "build1"}); !errors.Is(err, errIdentityUnlinked) {
		t.Fatalf("an unlinked identity ran a host verb with no role granted: %v", err)
	}
}

func TestWithNoRoleALinkedIdentityCannotRunAPersonVerb(t *testing.T) {
	h, st := linkedHub(t, nil, nil)
	if err := st.AddPerson(state.Person{ID: "alex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("alex", []string{"chat:1"}); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.authorize(ctx, []string{"person", "link", "local", "discord:9"}); !errors.Is(err, errPersonNeedsOperator) {
		t.Fatalf("a linked identity with no role ran a person verb: %v, want errPersonNeedsOperator", err)
	}
	if _, err := h.authorize(ctx, []string{"host", "rm", "build1"}); err != nil {
		t.Fatalf("a linked identity with no role was refused a host verb: %v", err)
	}
}

func TestWithNoRoleTheLocalOwnerRunsThePersonVerbs(t *testing.T) {
	h, _ := linkedHub(t, nil, nil)
	if _, err := h.authorize(withLocalPrincipal(context.Background()), []string{"person", "link", "local", "discord:9"}); err != nil {
		t.Fatalf("the local owner was refused a person verb: %v", err)
	}
}

func TestASessionMayNotAddAPersonThroughTheHub(t *testing.T) {
	h, _ := linkedHub(t, []state.Session{{Name: "revue"}}, nil)
	ctx := withSessionPrincipal(context.Background(), "revue")
	if _, err := h.authorize(ctx, []string{"person", "add", "sam"}); err == nil {
		t.Fatal("a session added a person")
	}
}

func TestThePersonVerbsAddLinkAndList(t *testing.T) {
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addPersonCommands(reg, newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), st); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := cli.Plain(reg.Dispatch(ctx, []string{"person", "add", "sam"})); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Plain(reg.Dispatch(ctx, []string{"person", "link", "sam", "discord:1", "telegram:5521"})); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Plain(reg.Dispatch(ctx, []string{"person", "add", "sam"})); err == nil {
		t.Fatal("a second sam was added")
	}
	if _, err := cli.Plain(reg.Dispatch(ctx, []string{"person", "link", "alex", "discord:1"})); err == nil {
		t.Fatal("alex took an identity sam holds")
	}
	if _, err := cli.Plain(reg.Dispatch(ctx, []string{"person", "link", "sam", "not an identity"})); err == nil {
		t.Fatal("a malformed identity was linked")
	}
	out, err := cli.Plain(reg.Dispatch(ctx, []string{"person", "list"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "sam") || !strings.Contains(out, "discord:1, telegram:5521") {
		t.Fatalf("person list = %q, want sam with both identities", out)
	}
}

func TestAFreshDaemonListsOnlyTheLocalPerson(t *testing.T) {
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	out, err := listPeople(clitext.NewMessages(), i18n.English, st, false)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(out, "\n"); len(lines) != 1 || !strings.HasPrefix(out, state.LocalPersonID) {
		t.Fatalf("a fresh daemon lists %q, want one local line", out)
	}
}

func TestWhoamiNamesThePersonRoleAndOrganisations(t *testing.T) {
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	out, err := whoamiDaemonOut(withLocalPrincipal(context.Background()), clitext.NewMessages(), i18n.English, false, st)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"person local, named local", "role owner on the daemon", "organisations: none yet"} {
		if !strings.Contains(out, want) {
			t.Fatalf("whoami %q lacks %q", out, want)
		}
	}
	raw, err := whoamiDaemonOut(withLocalPrincipal(context.Background()), clitext.NewMessages(), i18n.English, true, st)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Person        string   `json:"person"`
		Role          string   `json:"role"`
		Organisations []string `json:"organisations"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	if body.Person != state.LocalPersonID || body.Role != "owner" || body.Organisations == nil {
		t.Fatalf("whoami JSON = %+v, want local, owner and an empty organisation list", body)
	}
}

func TestAMemberOfAnotherPersonAnswersNoApprovalAddressedToSam(t *testing.T) {
	h := answerHub(t, nil, map[string]approval.Request{"abc": {Tool: "Bash", Subject: "ls", Person: "sam"}})
	if _, err := h.st.SetRole("chat:1", "member", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.st.AddPerson(state.Person{ID: "alex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.st.LinkIdentities("alex", []string{"chat:1"}); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.authorize(ctx, []string{"approve", "allow", "abc"}); err == nil {
		t.Fatal("a member linked to alex answered an approval addressed to sam")
	}
}

func TestTheApprovalIsAddressedToTheSessionsPerson(t *testing.T) {
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddPerson(state.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Name: "revue", Person: "sam"}); err != nil {
		t.Fatal(err)
	}
	desk := &approvalDesk{store: st}
	if got := desk.addressed("revue", approval.Request{Tool: "Bash", Subject: "ls"}); got.Person != "sam" || got.Tool != "Bash" {
		t.Fatalf("the request for revue is addressed to %q, want sam", got.Person)
	}
}

func samApprovalHub(t *testing.T) *hub {
	t.Helper()
	h := answerHub(t, nil, map[string]approval.Request{"abc": {Tool: "Bash", Subject: "ls", Person: "sam"}})
	for _, person := range []string{"sam", "alex"} {
		if err := h.st.AddPerson(state.Person{ID: person}); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func TestAnOperatorLinkedToSamAnswersAnApprovalAddressedToSam(t *testing.T) {
	h := samApprovalHub(t)
	if _, err := h.st.LinkIdentities("sam", []string{"chat:2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.st.SetRole("chat:2", "operator", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:2"), []string{"approve", "allow", "abc"}); err != nil {
		t.Fatalf("an operator linked to sam was refused an approval addressed to sam: %v", err)
	}
}

func TestAnOperatorLinkedToAlexCannotAnswerAnApprovalAddressedToSam(t *testing.T) {
	h := samApprovalHub(t)
	if _, err := h.st.LinkIdentities("alex", []string{"chat:1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.st.SetRole("chat:1", "operator", ""); err != nil {
		t.Fatal(err)
	}
	_, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), []string{"approve", "allow", "abc"})
	if addressed, found := errors.AsType[*approvalPersonError](err); !found || addressed.person != "sam" {
		t.Fatalf("an operator linked to alex answered an approval addressed to sam: %v", err)
	}
}

func TestAnOwnerLinkedToAlexAnswersAnApprovalAddressedToSam(t *testing.T) {
	h := samApprovalHub(t)
	if _, err := h.st.LinkIdentities("alex", []string{"chat:3"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.st.SetRole("chat:3", "owner", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:3"), []string{"approve", "allow", "abc"}); err != nil {
		t.Fatalf("an owner linked to alex was refused an approval addressed to sam: %v", err)
	}
}

func TestADeviceLinkedToAlexCannotAnswerAnApprovalAddressedToSam(t *testing.T) {
	h := samApprovalHub(t)
	if _, err := h.st.LinkIdentities("alex", []string{"device:laptop"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.st.SetRole("device:laptop", "operator", ""); err != nil {
		t.Fatal(err)
	}
	ctx := withDevicePrincipal(context.Background(), authz.DevicePrincipal("laptop"))
	_, err := h.authorize(ctx, []string{"approve", "allow", "abc"})
	if addressed, found := errors.AsType[*approvalPersonError](err); !found || addressed.person != "sam" {
		t.Fatalf("a device linked to alex answered an approval addressed to sam: %v", err)
	}
}
