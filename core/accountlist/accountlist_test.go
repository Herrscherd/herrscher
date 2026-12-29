package accountlist_test

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestMain(m *testing.M) {
	backendfixture.Declare(&plugin.Default)
	os.Exit(m.Run())
}

func known() accountlist.List {
	return accountlist.List{
		{Vendor: backendfixture.Kind, Name: contracts.NativeProfile, State: accountlist.Unknown},
		{Vendor: backendfixture.Kind, Name: "work", Default: true, State: accountlist.Connected},
		{Vendor: backendfixture.Kind, Name: "home", State: accountlist.Disconnected},
	}
}

func TestParseReadsWhatAMachinePrints(t *testing.T) {
	printed, err := json.Marshal(known())
	if err != nil {
		t.Fatal(err)
	}
	read, err := accountlist.Parse(printed)
	if err != nil || !sameAccounts(read, known()) {
		t.Fatalf("Parse = %+v, %v, want %+v", read, err, known())
	}
}

func TestParseDropsAnAccountThatCannotExistHere(t *testing.T) {
	for name, account := range map[string]accountlist.Account{
		"vendor": {Vendor: "nobody", Name: "work", State: accountlist.Connected},
		"name":   {Vendor: backendfixture.Kind, Name: "../work\x1b[31m", State: accountlist.Connected},
		"state":  {Vendor: backendfixture.Kind, Name: "work", State: "rich"},
	} {
		t.Run(name, func(t *testing.T) {
			printed, err := json.Marshal(append(known(), account))
			if err != nil {
				t.Fatal(err)
			}
			read, err := accountlist.Parse(printed)
			if err != nil || !sameAccounts(read, known()) {
				t.Fatalf("Parse = %+v, %v, want the known accounts alone", read, err)
			}
		})
	}
}

func TestParseRefusesWhatIsNotAList(t *testing.T) {
	if read, err := accountlist.Parse([]byte("usage: herrscher")); err == nil {
		t.Fatalf("Parse = %+v, want an error", read)
	}
}

func TestRenderTextPrintsOneLinePerAccount(t *testing.T) {
	text, err := known().RenderText(clitext.NewMessages(), i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"testbackend native     unknown status",
		"testbackend work       connected (default)",
		"testbackend home       not connected",
	}, "\n")
	if text != want {
		t.Fatalf("RenderText =\n%s\nwant\n%s", text, want)
	}
}

func sameAccounts(left, right accountlist.List) bool {
	a, errA := json.Marshal(left)
	b, errB := json.Marshal(right)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}
