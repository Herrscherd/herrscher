package agent

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func memberOfVSK(org, person string) bool {
	return org == "vsk" && person == "alice"
}

func TestParseVisibilityReadsEveryWordAndRefusesTheRest(t *testing.T) {
	for text, want := range map[string]Visibility{
		"":         VisibilityEveryone(),
		"everyone": VisibilityEveryone(),
		"owner":    VisibilityOwner(),
		"org:vsk":  {kind: kindOrg, org: "vsk"},
		"owner\n":  VisibilityOwner(),
	} {
		got, err := ParseVisibility(text)
		if err != nil || got != want {
			t.Fatalf("ParseVisibility(%q) = %v, %v, want %v", text, got, err, want)
		}
	}
	for _, text := range []string{"nobody", "org:", "org:   ", "orgs:vsk"} {
		if _, err := ParseVisibility(text); err == nil {
			t.Fatalf("ParseVisibility(%q) accepted a word it must refuse", text)
		}
	}
}

func TestVisibilityWordsRoundTrip(t *testing.T) {
	for _, visibility := range []Visibility{VisibilityEveryone(), VisibilityOwner(), {kind: kindOrg, org: "vsk"}} {
		got, err := ParseVisibility(visibility.String())
		if err != nil || got != visibility {
			t.Fatalf("round trip of %q = %v, %v", visibility.String(), got, err)
		}
	}
}

func TestMayUseDecidesWhoMayMakeTheAgentWork(t *testing.T) {
	cases := []struct {
		name       string
		visibility Visibility
		person     string
		allowed    bool
	}{
		{"everyone admits a person", VisibilityEveryone(), "alice", true},
		{"everyone admits a guest", VisibilityEveryone(), "", true},
		{"owner admits the local person", VisibilityOwner(), authz.LocalPersonID, true},
		{"owner refuses another person", VisibilityOwner(), "alice", false},
		{"owner refuses a guest", VisibilityOwner(), "", false},
		{"org admits a member", Visibility{kind: kindOrg, org: "vsk"}, "alice", true},
		{"org refuses a non member", Visibility{kind: kindOrg, org: "vsk"}, "bob", false},
		{"org refuses a guest", Visibility{kind: kindOrg, org: "vsk"}, "", false},
		{"org admits the local person", Visibility{kind: kindOrg, org: "other"}, authz.LocalPersonID, true},
	}
	for _, tc := range cases {
		current := Agent{Name: "scripter", Visibility: tc.visibility}
		err := MayUse(tc.person, current, memberOfVSK)
		if (err == nil) != tc.allowed {
			t.Fatalf("%s: MayUse = %v, want allowed %v", tc.name, err, tc.allowed)
		}
	}
}

func TestMayUseRefusalIsKeyedOnTheAgent(t *testing.T) {
	err := MayUse("bob", Agent{Name: "scripter", Visibility: VisibilityOwner()}, memberOfVSK)
	refused, ok := errors.AsType[*VisibilityRefusedError](err)
	if !ok || refused.Agent != "scripter" {
		t.Fatalf("refusal = %v, want a VisibilityRefusedError on scripter", err)
	}
	if refused.MessageKey() != clitext.HostErrAgentVisibility {
		t.Fatalf("refusal key = %q", refused.MessageKey())
	}
}

func TestUnreadableVisibilityClosesTheAgentToTheLocalPerson(t *testing.T) {
	current := Agent{Name: "scripter", Visibility: VisibilityEveryone(), VisibilityErr: errors.New("unreadable")}
	if err := MayUse("alice", current, memberOfVSK); err == nil {
		t.Fatal("an agent whose visibility cannot be read admitted a person")
	}
	if err := MayUse(authz.LocalPersonID, current, memberOfVSK); err != nil {
		t.Fatalf("the local person refused on an unreadable visibility: %v", err)
	}
}

func TestStoredVisibilityIsReadBack(t *testing.T) {
	store := NewStore(t.TempDir())
	created, err := store.Create(CreateSpec{Name: "scripter", Backend: "cedar"})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Get("scripter"); got.Visibility != VisibilityEveryone() {
		t.Fatalf("a fresh agent is %v, want everyone", got.Visibility)
	}
	if err := store.SetVisibility("scripter", VisibilityOwner()); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Get("scripter"); got.Visibility != VisibilityOwner() || got.VisibilityErr != nil {
		t.Fatalf("stored visibility = %v (%v), want owner", got.Visibility, got.VisibilityErr)
	}
	if err := store.SetVisibility("scripter", VisibilityEveryone()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(created.Home, visibilityFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("restoring everyone left the file behind: %v", err)
	}
}

func TestGarbledVisibilityFileIsReadAsOwnerOnly(t *testing.T) {
	store := NewStore(t.TempDir())
	created, err := store.Create(CreateSpec{Name: "scripter", Backend: "cedar"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(created.Home, visibilityFile), []byte("nobody\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ := store.Get("scripter")
	if got.VisibilityErr == nil || got.EffectiveVisibility() != VisibilityOwner() {
		t.Fatalf("garbled file read as %v (%v), want owner with an error", got.EffectiveVisibility(), got.VisibilityErr)
	}
}

func TestRosterRefusesAVisibilityNamingAnUnknownOrganisation(t *testing.T) {
	st := NewStore(t.TempDir())
	if _, err := st.Create(CreateSpec{Name: "cedar", Backend: "cedar"}); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	roster := NewRoster(RosterNeeds{Store: st, OrgKnown: func(string) bool { return false }})
	err := roster.Set("cedar", FieldVisibility, "org:ghost")
	if unknown, ok := errors.AsType[*UnknownOrganisationError](err); !ok || unknown.Name != "ghost" {
		t.Fatalf("Set gave %v, want the organisation ghost refused", err)
	}
	if got, _ := st.Get("cedar"); got.Visibility.String() != "everyone" {
		t.Fatalf("visibility = %q after a refused change, want everyone", got.Visibility.String())
	}
}

func TestRosterStoresAVisibilityNamingAKnownOrganisation(t *testing.T) {
	st := NewStore(t.TempDir())
	if _, err := st.Create(CreateSpec{Name: "cedar", Backend: "cedar"}); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	roster := NewRoster(RosterNeeds{Store: st, OrgKnown: func(org string) bool { return org == "vsk" }})
	if err := roster.Set("cedar", FieldVisibility, "org:vsk"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got, _ := st.Get("cedar"); got.Visibility.String() != "org:vsk" {
		t.Fatalf("visibility = %q, want org:vsk", got.Visibility.String())
	}
}
