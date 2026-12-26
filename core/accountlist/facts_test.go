package accountlist_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestUnknownFactsAreLeftOutOfTheJSON(t *testing.T) {
	printed := marshalOne(t, accountlist.Account{Vendor: backendfixture.Kind, Name: "work"})
	for _, field := range []string{`"plan"`, `"status"`, `"authMode"`, `"limits"`, `"projectCount"`, `"keyHint"`} {
		if strings.Contains(printed, field) {
			t.Fatalf("unknown fact %s printed in %s", field, printed)
		}
	}
}

func TestKnownZeroProjectCountIsPrinted(t *testing.T) {
	zero := 0
	printed := marshalOne(t, accountlist.Account{Vendor: backendfixture.Kind, Name: "work", Facts: accountlist.Facts{ProjectCount: &zero}})
	if !strings.Contains(printed, `"projectCount":0`) {
		t.Fatalf("known zero project count missing in %s", printed)
	}
}

func TestFactsKeepTheUsageNames(t *testing.T) {
	count := 2
	printed := marshalOne(t, accountlist.Account{Vendor: backendfixture.Kind, Name: "work", Facts: accountlist.Facts{
		Plan:         "max",
		Status:       accountlist.LimitsReady,
		AuthMode:     accountlist.AuthKey,
		ProjectCount: &count,
		KeyHint:      "sk-ant…1234",
	}})
	for _, field := range []string{`"plan":"max"`, `"status":"ready"`, `"authMode":"key"`, `"projectCount":2`, `"keyHint":"sk-ant…1234"`} {
		if !strings.Contains(printed, field) {
			t.Fatalf("%s missing in %s", field, printed)
		}
	}
}

func TestParseDropsFactValuesThatAreNotKnown(t *testing.T) {
	answer := []byte(`[{"vendor":"` + backendfixture.Kind + `","name":"work","state":"connected",` +
		`"plan":"bad plan\u0007","status":"maybe","authMode":"oauth","projectCount":-1,"keyHint":"sk-ant-\u0007"}]`)
	read, err := accountlist.Parse(answer)
	if err != nil || len(read) != 1 {
		t.Fatalf("Parse = %+v, %v", read, err)
	}
	facts := read[0].Facts
	if facts.Plan != "" || facts.Status != "" || facts.AuthMode != "" || facts.ProjectCount != nil || facts.KeyHint != "" {
		t.Fatalf("untrusted facts kept: %+v", facts)
	}
}

func TestAttachGivesFactsOnlyToTheAccountTheyBelongTo(t *testing.T) {
	count := 1
	list := accountlist.List{
		{Vendor: backendfixture.Kind, Name: "work"},
		{Vendor: backendfixture.Kind, Name: "home"},
	}
	list.Attach(map[accountlist.Key]accountlist.Facts{
		{Vendor: backendfixture.Kind, Name: "work"}: {Plan: "pro", ProjectCount: &count},
	})
	if list[0].Plan != "pro" || list[0].ProjectCount == nil || *list[0].ProjectCount != 1 {
		t.Fatalf("work facts = %+v", list[0].Facts)
	}
	if list[1].Plan != "" || list[1].ProjectCount != nil {
		t.Fatalf("home got facts: %+v", list[1].Facts)
	}
}

func TestKeyHintShowsOnlyPublicPrefixAndTail(t *testing.T) {
	key := "sk-ant-api03-SECRETMIDDLEPART-9876"
	hint := accountlist.KeyHint(key)
	if hint != "sk-ant…9876" {
		t.Fatalf("KeyHint = %q", hint)
	}
	if strings.Contains(hint, "SECRET") {
		t.Fatalf("hint leaks the key: %q", hint)
	}
}

func TestKeyHintOfAShortKeyIsEmpty(t *testing.T) {
	if hint := accountlist.KeyHint("sk-short"); hint != "" {
		t.Fatalf("KeyHint of a short key = %q", hint)
	}
}

func TestAccountJSONNeverCarriesAFullKey(t *testing.T) {
	key := "sk-proj-" + strings.Repeat("ab", 14) + "SECRETTAIL0001"
	hint := accountlist.KeyHint(key)
	printed := marshalOne(t, accountlist.Account{Vendor: backendfixture.Kind, Name: "api", Facts: accountlist.Facts{AuthMode: accountlist.AuthKey, KeyHint: hint}})
	if strings.Contains(printed, key) || strings.Contains(printed, "ababab") {
		t.Fatalf("key material in %s", printed)
	}
}

func marshalOne(t *testing.T, account accountlist.Account) string {
	t.Helper()
	printed, err := json.Marshal(accountlist.List{account})
	if err != nil {
		t.Fatal(err)
	}
	return string(printed)
}
