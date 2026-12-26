package accountlist_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func parseOne(t *testing.T, account accountlist.Account) accountlist.Account {
	t.Helper()
	printed, err := json.Marshal(accountlist.List{account})
	if err != nil {
		t.Fatal(err)
	}
	read, err := accountlist.Parse(printed)
	if err != nil || len(read) != 1 {
		t.Fatalf("Parse = %+v, %v, want the account kept", read, err)
	}
	return read[0]
}

func TestParseKeepsTheLoginOfAConnectedAccount(t *testing.T) {
	got := parseOne(t, accountlist.Account{Vendor: backendfixture.Kind, Name: "work", State: accountlist.Connected, Login: "ana@example.com"})
	if got.Login != "ana@example.com" || got.State != accountlist.Connected {
		t.Fatalf("Parse dropped the login of a connected account: %+v", got)
	}
}

func TestParseAcceptsAConnectedAccountWithoutLogin(t *testing.T) {
	got := parseOne(t, accountlist.Account{Vendor: backendfixture.Kind, Name: "work", State: accountlist.Connected})
	if got.Login != "" || got.State != accountlist.Connected {
		t.Fatalf("Parse = %+v, want connected without a login", got)
	}
}

func TestParseNeverKeepsALoginOfADisconnectedOrUnknownAccount(t *testing.T) {
	for _, state := range []accountlist.State{accountlist.Disconnected, accountlist.Unknown} {
		got := parseOne(t, accountlist.Account{Vendor: backendfixture.Kind, Name: "work", State: state, Login: "ana@example.com"})
		if got.Login != "" || got.State != state {
			t.Fatalf("Parse(%s) = %+v, want the account without its login", state, got)
		}
	}
}

func TestParseDropsADubiousLoginAndKeepsTheAccount(t *testing.T) {
	for name, login := range map[string]string{
		"control character": "ana@example.com\x1b[31m",
		"newline":           "ana\n@example.com",
		"over the bound":    strings.Repeat("a", 255),
	} {
		t.Run(name, func(t *testing.T) {
			got := parseOne(t, accountlist.Account{Vendor: backendfixture.Kind, Name: "work", State: accountlist.Connected, Login: login})
			if got.Login != "" || got.State != accountlist.Connected || got.Name != "work" {
				t.Fatalf("Parse = %+v, want the account kept without the dubious login", got)
			}
		})
	}
}

func TestParseKeepsALoginAtTheBound(t *testing.T) {
	got := parseOne(t, accountlist.Account{Vendor: backendfixture.Kind, Name: "work", State: accountlist.Connected, Login: strings.Repeat("a", 254)})
	if len(got.Login) != 254 {
		t.Fatalf("Parse cut a login at the bound: %d bytes", len(got.Login))
	}
}

func TestTextShowsTheLoginAfterTheState(t *testing.T) {
	list := accountlist.List{{Vendor: backendfixture.Kind, Name: "work", Default: true, State: accountlist.Connected, Login: "ana@example.com"}}
	text, err := list.RenderText(clitext.NewMessages(), i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	want := "testbackend work       connected [ana@example.com] (default)"
	if text != want {
		t.Fatalf("RenderText = %q, want %q", text, want)
	}
}

func TestJSONOmitsTheLoginWhenUnknown(t *testing.T) {
	printed, err := json.Marshal(accountlist.List{{Vendor: backendfixture.Kind, Name: "work", State: accountlist.Connected}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(printed), `"login"`) {
		t.Fatalf("login present although unknown: %s", printed)
	}
}
