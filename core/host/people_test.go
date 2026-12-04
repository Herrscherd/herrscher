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
	return authzHub(t, st, []string{"session", "send"}, []string{"person", "add"}, []string{"host", "rm"}), st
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
