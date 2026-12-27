package whoamicmd

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type directory struct {
	known   access.Identity
	failure error
	asked   []authz.Principal
}

func (d *directory) whois(principal authz.Principal) (access.Identity, error) {
	d.asked = append(d.asked, principal)
	return d.known, d.failure
}

func ask(t *testing.T, people *directory, args ...string) (string, error) {
	t.Helper()
	messages := clitext.NewMessages()
	node, err := Command(Needs{Messages: messages, Language: func() i18n.Language { return i18n.English }, Whois: people.whois})
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(messages)
	if mountErr := reg.MountNative(node); mountErr != nil {
		t.Fatal(mountErr)
	}
	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: "chat:sam"})
	result, err := reg.Dispatch(ctx, append([]string{commandName}, args...))
	return cli.Render(messages, result, err, slices.Contains(args, "--json"), i18n.English)
}

func TestTheAnswerNamesThePersonItsRoleAndItsOrganisations(t *testing.T) {
	people := &directory{known: access.Identity{Person: "sam", Name: "Sam", Role: "operator", Organisations: []string{"oak", "cedar"}}}
	answer, err := ask(t, people)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"person sam, named Sam", "role operator on the daemon", "organisations: oak and cedar"} {
		if !strings.Contains(answer, want) {
			t.Errorf("whoami = %q, want %q in it", answer, want)
		}
	}
	if len(people.asked) != 1 || people.asked[0].ID != "chat:sam" {
		t.Errorf("asked about %+v, want the caller alone", people.asked)
	}
}

func TestTheAnswerSaysThereIsNoOrganisationAndHidesAnUnknownPerson(t *testing.T) {
	answer, err := ask(t, &directory{known: access.Identity{Role: "none"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(answer, "organisations: none yet") || strings.Contains(answer, "person ") {
		t.Errorf("whoami = %q, want no organisation and no person", answer)
	}
}

func TestTheDocumentKeepsItsFields(t *testing.T) {
	answer, err := ask(t, &directory{known: access.Identity{Person: "sam", Name: "Sam", Role: "none", Organisations: []string{}}}, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Person        string   `json:"person"`
		PersonName    string   `json:"personName"`
		Role          string   `json:"role"`
		Organisations []string `json:"organisations"`
	}
	if err := json.Unmarshal([]byte(answer), &body); err != nil {
		t.Fatalf("whoami --json = %q: %v", answer, err)
	}
	if body.Person != "sam" || body.PersonName != "Sam" || body.Role != "none" || body.Organisations == nil {
		t.Errorf("whoami --json = %+v, want sam, Sam, none and an empty list", body)
	}
}

func TestAnUnreadableRoleTableIsReturned(t *testing.T) {
	broken := errors.New("the role table is torn")
	if _, err := ask(t, &directory{failure: broken}); !errors.Is(err, broken) {
		t.Errorf("error = %v, want %v", err, broken)
	}
}

func TestTheArgumentsAreReadWithoutADaemon(t *testing.T) {
	input, err := Parse(clitext.NewMessages(), []string{"--json"})
	if err != nil || !input.JSON {
		t.Errorf("Parse = %+v, %v, want the document asked for", input, err)
	}
}
