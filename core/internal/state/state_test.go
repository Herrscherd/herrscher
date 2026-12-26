package state

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func TestSessionIncarnationIsStableUntilRecreation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := NewState(path)
	if err := st.AddSessionInSlot(Session{Name: "alpha", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	first, ok := st.FindSession("alpha")
	if !ok || first.Incarnation == "" {
		t.Fatalf("new session incarnation = %q, want non-empty", first.Incarnation)
	}

	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	stable, ok := reloaded.FindSession("alpha")
	if !ok || stable.Incarnation != first.Incarnation {
		t.Fatalf("incarnation after reload = %q, want %q", stable.Incarnation, first.Incarnation)
	}

	if _, err := reloaded.RemoveSession("alpha"); err != nil {
		t.Fatal(err)
	}
	if err := reloaded.AddSessionInSlot(Session{
		Name: "alpha", ChannelID: "c2",
		Incarnation: first.Incarnation,
	}, nil); err != nil {
		t.Fatal(err)
	}
	recreated, ok := reloaded.FindSession("alpha")
	if !ok || recreated.Incarnation == "" {
		t.Fatalf("recreated session incarnation = %q, want non-empty", recreated.Incarnation)
	}
	if recreated.Incarnation == first.Incarnation {
		t.Fatalf("recreated session reused incarnation %q", recreated.Incarnation)
	}
}

func TestAddedSessionsGetDistinctIncarnationsThatPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := NewState(path)
	for _, name := range []string{"first", "second"} {
		if err := st.AddSessionInSlot(Session{Name: name, ChannelID: "c1"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	first, _ := st.FindSession("first")
	second, _ := st.FindSession("second")
	if first.Incarnation == "" || first.Incarnation == second.Incarnation {
		t.Fatalf("incarnations = %q and %q, want two distinct non-empty values", first.Incarnation, second.Incarnation)
	}

	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	persisted, ok := reloaded.FindSession("first")
	if !ok || persisted.Incarnation != first.Incarnation {
		t.Fatalf("persisted incarnation = %q, in-memory = %q", persisted.Incarnation, first.Incarnation)
	}
}

func TestStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	s.Home = home.Ref{ID: "123", Type: "category"}
	s.Sessions = []Session{{Name: "foo", ChannelID: "c1", Type: "text", Cmd: "banyan"}}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Home.ID != "123" || len(got.Sessions) != 1 {
		t.Fatalf("round-trip mismatch: %+v", got)
	}
}

func TestLoadStateMissingFileIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nope.json")
	s, err := LoadState(path)
	if err != nil {
		t.Fatalf("missing file should not error, got %v", err)
	}
	if len(s.Sessions) != 0 {
		t.Fatal("expected empty state")
	}
}

func TestSessionMutations(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "s.json"))
	if err := s.AddSessionInSlot(Session{Name: "a", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.FindSession("a"); !ok {
		t.Fatal("expected to find a")
	}
	if err := s.AddSessionInSlot(Session{Name: "a"}, nil); err == nil {
		t.Fatal("duplicate session name should error")
	}
	if _, err := s.RemoveSession("a"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.FindSession("a"); ok {
		t.Fatal("a should be gone")
	}
}

func TestQualifiedName(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
		logical    string
		want       string
	}{
		{"namespaced", "alice", "foo", "alice__foo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewState(filepath.Join(t.TempDir(), "s.json"))
			s.InstanceID = tt.instanceID
			if got := s.QualifiedName(tt.logical); got != tt.want {
				t.Fatalf("QualifiedName(%q) with id %q = %q, want %q", tt.logical, tt.instanceID, got, tt.want)
			}
		})
	}
}

func TestSetInstanceIDRefusesAnotherID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	s := NewState(path)
	if err := s.SetInstanceID("alice"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetInstanceID("bob"); !errors.Is(err, ErrInstanceIDRecorded) {
		t.Fatalf("SetInstanceID(bob) = %v, want ErrInstanceIDRecorded", err)
	}
	if err := s.SetInstanceID("alice"); err != nil {
		t.Fatalf("SetInstanceID(alice) again = %v, want nil", err)
	}
	got, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.InstanceID != "alice" {
		t.Fatalf("InstanceID on disk = %q, want alice", got.InstanceID)
	}
}

func TestSetInstanceIDPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	s := NewState(path)
	if err := s.SetInstanceID("alice"); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.InstanceID != "alice" {
		t.Fatalf("InstanceID not persisted: %q", got.InstanceID)
	}
}

func TestSetWorkspacePersists(t *testing.T) {
	p := t.TempDir() + "/s.json"
	s := NewState(p)
	if err := s.SetWorkspace("/home/u/dev"); err != nil {
		t.Fatalf("SetWorkspace: %v", err)
	}
	reloaded, err := LoadState(p)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if reloaded.Workspace != "/home/u/dev" {
		t.Fatalf("workspace not persisted: %q", reloaded.Workspace)
	}
}

func TestSessionProjectRoundTrips(t *testing.T) {
	p := t.TempDir() + "/s.json"
	s := NewState(p)
	if err := s.AddSessionInSlot(Session{Name: "x", ChannelID: "c", Project: "myproj"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	reloaded, err := LoadState(p)
	must(t, err)
	got, ok := reloaded.FindSession("x")
	if !ok || got.Project != "myproj" {
		t.Fatalf("project not persisted: %+v", got)
	}
}

func TestSessionLearningConfigRoundTrips(t *testing.T) {
	p := t.TempDir() + "/s.json"
	s := NewState(p)
	if err := s.AddSessionInSlot(Session{
		Name: "x", ChannelID: "c",
		Extractor: "roblox", Journal: ".neublox/calls.log", ConsolidateEvery: 5,
	}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	reloaded, err := LoadState(p)
	must(t, err)
	got, ok := reloaded.FindSession("x")
	if !ok || got.Extractor != "roblox" || got.Journal != ".neublox/calls.log" || got.ConsolidateEvery != 5 {
		t.Fatalf("learning config not persisted: %+v", got)
	}
}

func TestBoundGateways(t *testing.T) {
	cases := []struct {
		name string
		sess Session
		want []string
	}{
		{"explicit", Session{Gateways: []string{"terminal"}}, []string{"terminal"}},
		{"both", Session{Gateways: []string{"chat", "terminal"}}, []string{"chat", "terminal"}},
		{"a channel without gateways is empty (host resolves)", Session{ChannelID: "c1"}, nil},
		{"empty no channel", Session{}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.sess.BoundGateways()
			if !slices.Equal(got, tc.want) {
				t.Errorf("BoundGateways() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSetBackendTargetRewritesVendorCmdAndClearsResume(t *testing.T) {
	dir := t.TempDir()
	st, err := LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	must(t, st.AddSessionInSlot(Session{Name: "alpha", Vendor: "banyan", Cmd: "banyan --model banyan-opal-4-8 --effort high", ResumeToken: "tok-abc"}, nil))

	if ok, setErr := st.SetBackendTarget("alpha", "cedar", "cedar --model gum-5-cedar", ""); setErr != nil || !ok {
		t.Fatal("expected SetBackendTarget to report a match")
	}

	got, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("session vanished")
	}
	if got.Vendor != "cedar" || got.Cmd != "cedar --model gum-5-cedar" {
		t.Fatalf("vendor/cmd not rewritten: %+v", got)
	}
	if got.ResumeToken != "" {
		t.Fatalf("resume token must be cleared, got %q", got.ResumeToken)
	}
	ok, err = st.SetBackendTarget("ghost", "banyan", "banyan", "")
	must(t, err)
	if ok {
		t.Fatal("unknown session must return false")
	}
}

func TestSetBudgetWritesAllFieldsAndPersists(t *testing.T) {
	dir := t.TempDir()
	st, err := LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	must(t, st.AddSessionInSlot(Session{Name: "alpha", CostCap: 5, PausedReason: pause.Cost}, nil))

	if err := st.SetBudget("alpha", 20, 1000, 30, 2000, 0); err != nil {
		t.Fatalf("SetBudget: %v", err)
	}

	got, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("session vanished")
	}
	if got.CostCap != 20 || got.TokenCap != 1000 || got.CohortCostCap != 30 || got.CohortTokenCap != 2000 {
		t.Fatalf("caps not written: %+v", got)
	}
	if got.PausedReason != 0 {
		t.Fatalf("paused reason = %v, want cleared", got.PausedReason)
	}

	if err := st.SetBudget("ghost", 1, 1, 1, 1, pause.Cost); err != nil {
		t.Fatalf("SetBudget on unknown session should be a no-op, got err: %v", err)
	}
}

func TestRolesRoundTripThroughTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := st.SetRole("chat:1234", "owner", "ada")
	if err != nil {
		t.Fatal(err)
	}
	if !first {
		t.Fatal("SetRole must report the first assignment: it changes what every unnamed caller gets")
	}
	first, err = st.SetRole("chat:5678", "viewer", "")
	if err != nil {
		t.Fatal(err)
	}
	if first {
		t.Fatal("only the first assignment is the first one")
	}

	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.RoleAssignments()
	if len(got) != 2 {
		t.Fatalf("RoleAssignments = %v, want two entries", got)
	}
	if got["chat:1234"].Role != "owner" || got["chat:1234"].Label != "ada" {
		t.Fatalf("chat:1234 = %+v, want owner/ada", got["chat:1234"])
	}
	if got["chat:5678"].Label != "" {
		t.Fatalf("chat:5678 label = %q, want empty", got["chat:5678"].Label)
	}
}

func TestRoleNamesDropsTheLabel(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:1234", "owner", "ada"); err != nil {
		t.Fatal(err)
	}
	names := st.RoleNames()
	if names["chat:1234"] != "owner" {
		t.Fatalf("RoleNames = %v, want chat:1234 -> owner", names)
	}
}

func TestRoleAccessorsHandBackCopies(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRole("chat:1234", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	st.RoleAssignments()["chat:1234"] = RoleAssignment{Role: "owner"}
	st.RoleNames()["chat:9999"] = "owner"
	if st.RoleNames()["chat:1234"] != "viewer" {
		t.Fatal("RoleAssignments handed out the live map")
	}
	if _, ok := st.RoleNames()["chat:9999"]; ok {
		t.Fatal("RoleNames handed out the live map")
	}
}

func TestRemoveRoleReportsWhetherItWasThere(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.SetRole("chat:1234", "owner", ""); err != nil {
		t.Fatal(err)
	}
	removed, err := st.RemoveRole("chat:1234")
	if err != nil {
		t.Fatal(err)
	}
	if !removed {
		t.Fatal("RemoveRole must report the removal")
	}
	removed, err = st.RemoveRole("chat:1234")
	if err != nil {
		t.Fatal(err)
	}
	if removed {
		t.Fatal("RemoveRole must not claim to remove what is not there")
	}
	if len(st.RoleAssignments()) != 0 {
		t.Fatal("the table must be empty again")
	}
}

func TestRevokingTheLastRoleMakesTheNextGrantTheFirstAgain(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.SetRole("chat:1234", "owner", ""); err != nil {
		t.Fatal(err)
	}
	if _, err = st.RemoveRole("chat:1234"); err != nil {
		t.Fatal(err)
	}
	first, err := st.SetRole("chat:5678", "owner", "")
	if err != nil {
		t.Fatal(err)
	}
	if !first {
		t.Fatal("an empty table means the next grant is the cliff again")
	}
}
