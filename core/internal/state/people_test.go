package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func writeRawState(t *testing.T, body map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func localOnly() []Person {
	return []Person{{ID: LocalPersonID, Name: LocalPersonID, Identities: []string{LocalPersonID}}}
}

func TestAnEmptyStateGetsTheLocalPersonWithoutAsking(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := st.SnapshotPeople(); !sameJSON(got, localOnly()) {
		t.Fatalf("an empty state holds %+v, want only the local person", got)
	}
}

func TestAnExistingStateWithoutPeopleGetsTheLocalPersonOnceWithItsSessions(t *testing.T) {
	path := writeRawState(t, map[string]any{
		"format":   CurrentFormat,
		"sessions": []map[string]any{{"name": "alpha", "channelID": "c1"}, {"name": "beta", "agent": "coder", "channelID": "c2"}, {"name": "visitor", "channelID": "c3", "guest": true}},
	})
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.PersonOfSession("visitor"); got != "" {
		t.Fatalf("the guest session belongs to %q after the migration, want nobody", got)
	}
	if got := st.SnapshotPeople(); !sameJSON(got, localOnly()) {
		t.Fatalf("migrated people = %+v, want only the local person", got)
	}
	for _, name := range []string{"alpha", "beta"} {
		if got := st.PersonOfSession(name); got != LocalPersonID {
			t.Fatalf("session %s belongs to %q after the migration, want local", name, got)
		}
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.SnapshotPeople(); !sameJSON(got, localOnly()) {
		t.Fatalf("second load holds %+v, the migration must run once", got)
	}
	if got := reloaded.PersonOfSession("beta"); got != LocalPersonID {
		t.Fatalf("second load gives beta %q, want local", got)
	}
}

func TestAStateThatAlreadyHasPeopleKeepsThem(t *testing.T) {
	path := writeRawState(t, map[string]any{
		"format":   CurrentFormat,
		"people":   []map[string]any{{"id": "sam", "identities": []string{"chat:1"}}},
		"sessions": []map[string]any{{"name": "alpha", "person": "sam", "channelID": "c1"}},
	})
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.SnapshotPeople(); len(got) != 1 || got[0].ID != "sam" {
		t.Fatalf("people = %+v, want sam alone", got)
	}
	if got := st.PersonOfSession("alpha"); got != "sam" {
		t.Fatalf("alpha belongs to %q, want sam", got)
	}
}

func TestARoleNameThisBuildNoLongerDefinesRefusesTheState(t *testing.T) {
	for _, retired := range []string{"observer", "approver"} {
		path := writeRawState(t, map[string]any{
			"format": CurrentFormat,
			"roles":  map[string]any{"chat:1": map[string]any{"role": retired}},
		})
		_, err := LoadState(path)
		var unknown *UnknownRoleError
		if !errors.As(err, &unknown) {
			t.Fatalf("a state holding %q gave %v, want an UnknownRoleError", retired, err)
		}
		if unknown.Role != retired || unknown.Principal != "chat:1" {
			t.Fatalf("the error names %+v, want chat:1 holding %q", unknown, retired)
		}
		if _, err := ReadState(path); !errors.As(err, &unknown) {
			t.Fatalf("ReadState of a state holding %q gave %v, want an UnknownRoleError", retired, err)
		}
	}
}

func TestAStateWithCurrentRolesLoads(t *testing.T) {
	path := writeRawState(t, map[string]any{
		"format": CurrentFormat,
		"roles": map[string]any{
			"chat:1": map[string]any{"role": "owner"},
			"chat:2": map[string]any{"role": "member"},
			"chat:3": map[string]any{"role": "viewer"},
			"chat:4": map[string]any{"role": "operator"},
		},
	})
	if _, err := LoadState(path); err != nil {
		t.Fatalf("a state of the new roles was refused: %v", err)
	}
}

func TestAnIdentityBelongsToOnePerson(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddPerson(Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPerson(Person{ID: "alex", Identities: []string{"chat:1"}}); !errors.Is(err, ErrIdentityLinked) {
		t.Fatalf("adding alex with sam's identity gave %v, want ErrIdentityLinked", err)
	}
	if err := st.AddPerson(Person{ID: "alex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkIdentities("alex", []string{"chat:1"}); !errors.Is(err, ErrIdentityLinked) {
		t.Fatalf("linking sam's identity to alex gave %v, want ErrIdentityLinked", err)
	}
	if owner, linked := st.PersonOf("chat:1"); !linked || owner != "sam" {
		t.Fatalf("chat:1 belongs to %q, want sam", owner)
	}
	if err := st.AddPerson(Person{ID: "sam"}); !errors.Is(err, ErrPersonExists) {
		t.Fatalf("a second sam gave %v, want ErrPersonExists", err)
	}
	if _, err := st.LinkIdentities("nobody", []string{"chat:2"}); !errors.Is(err, ErrUnknownPerson) {
		t.Fatalf("linking to an unknown person gave %v, want ErrUnknownPerson", err)
	}
}

func TestLinkingTheSameIdentityTwiceKeepsOneCopy(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddPerson(Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := st.LinkIdentities("sam", []string{"wireless:5521"}); err != nil {
			t.Fatal(err)
		}
	}
	person, _ := st.FindPerson("sam")
	if !slices.Equal(person.Identities, []string{"wireless:5521"}) {
		t.Fatalf("sam holds %v, want one copy of wireless:5521", person.Identities)
	}
}

func TestASessionAddedWithoutAPersonBelongsToNobody(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(Session{Name: "alpha", ChannelID: "c1"}); err != nil {
		t.Fatal(err)
	}
	if got := st.PersonOfSession("alpha"); got != "" {
		t.Fatalf("alpha belongs to %q, want nobody", got)
	}
	if got := st.PersonOfSession("missing"); got != "" {
		t.Fatalf("an unknown session belongs to %q, want nobody", got)
	}
}

func TestAHumanHoldingASessionOnlyRoleRefusesTheState(t *testing.T) {
	for _, principal := range []string{"chat:1", "device:abc"} {
		for _, role := range []string{"steward", "agent"} {
			path := writeRawState(t, map[string]any{
				"format": CurrentFormat,
				"roles":  map[string]any{principal: map[string]any{"role": role}},
			})
			_, err := LoadState(path)
			var unknown *UnknownRoleError
			if !errors.As(err, &unknown) || unknown.Principal != principal {
				t.Fatalf("%s holding %q gave %v, want an UnknownRoleError naming it", principal, role, err)
			}
		}
	}
}

func TestASessionMayHoldTheStewardRole(t *testing.T) {
	path := writeRawState(t, map[string]any{
		"format": CurrentFormat,
		"roles":  map[string]any{"session:revue": map[string]any{"role": "steward"}},
	})
	if _, err := LoadState(path); err != nil {
		t.Fatalf("a session holding steward gave %v, want it to load", err)
	}
}

func sameJSON(got, want any) bool {
	gotJSON, gotErr := json.Marshal(got)
	wantJSON, wantErr := json.Marshal(want)
	return gotErr == nil && wantErr == nil && bytes.Equal(gotJSON, wantJSON)
}

func TestTheActorOfAPrincipalIsTheLinkedPersonOrNobody(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddPerson(Person{ID: "sam", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	st.Sessions = append(
		st.Sessions,
		Session{Name: "mine", Person: "sam"},
		Session{Name: "guest", Person: "", Guest: true},
		Session{Name: "orphan", Person: ""},
	)

	refused := []string{""}
	for _, principal := range refused {
		if _, err := st.ActorOfPrincipal(principal); !errors.Is(err, ErrCallerUnlinked) {
			t.Fatalf("%q gave err %v; want ErrCallerUnlinked", principal, err)
		}
	}

	cases := []struct {
		principal  string
		wantPerson string
	}{
		{principal: authz.LocalPrincipal, wantPerson: LocalPersonID},
		{principal: "chat:1", wantPerson: "sam"},
		{principal: authz.SessionPrefix + "mine", wantPerson: "sam"},
		{principal: "chat:9", wantPerson: ""},
		{principal: authz.SessionPrefix + "guest", wantPerson: ""},
		{principal: authz.SessionPrefix + "orphan", wantPerson: ""},
		{principal: authz.SessionPrefix + "missing", wantPerson: ""},
		{principal: "unverified:" + authz.LocalPrincipal, wantPerson: ""},
	}
	for _, tc := range cases {
		got, err := st.ActorOfPrincipal(tc.principal)
		if err != nil || got.Principal != tc.principal || got.Person != tc.wantPerson {
			t.Fatalf("%q gave %+v, %v; want person %q", tc.principal, got, err, tc.wantPerson)
		}
	}
}
