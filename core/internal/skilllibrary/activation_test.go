package skilllibrary

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func libraryWithSkills(t *testing.T, names ...string) (*Library, string) {
	t.Helper()
	lib, dir := openTemp(t)
	for _, name := range names {
		if _, _, err := lib.Create(context.Background(), personSpec(t, name), mustAuthor(t), bodyNamed(name, "v1"), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	return lib, dir
}

func standingNamed(t *testing.T, standings []Standing, name string) Standing {
	t.Helper()
	for index := range standings {
		if standings[index].Name == name {
			return standings[index]
		}
	}
	t.Fatalf("no standing for %s in %v", name, standings)
	return Standing{}
}

func TestStandingsHideALibrarySkillNotActivated(t *testing.T) {
	lib, _ := libraryWithSkills(t, "pdf-fill", "web")
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	if got := standingNamed(t, standings, "pdf-fill").Reason; got != ReasonNotActivated {
		t.Fatalf("pdf-fill reason = %v, want ReasonNotActivated", got)
	}
	if got := standingNamed(t, standings, "web"); got.Reason != ReasonActive || got.Current.Number == 0 {
		t.Fatalf("web standing = %+v, want active with its current version", got)
	}
	if hidden := Hidden(standings, map[string]bool{"web": true, "pdf-fill": true}); !slices.Equal(sortedKeys(hidden), []string{"pdf-fill"}) {
		t.Fatalf("hidden = %v, want only pdf-fill", hidden)
	}
}

func TestHiddenMasksNothingThatNoSetCites(t *testing.T) {
	lib, _ := libraryWithSkills(t, "pdf-fill", "web")
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	if hidden := Hidden(standings, map[string]bool{"web": true}); !slices.Equal(sortedKeys(hidden), nil) {
		t.Fatalf("hidden = %v, want none: pdf-fill is in no set", hidden)
	}
}

func TestStandingsActivateASkillWhoseConditionMatches(t *testing.T) {
	lib, _ := libraryWithSkills(t, "pdf-fill")
	session := t.TempDir()
	writeFile(t, filepath.Join(session, "docs", "guide.md"))
	standings, err := Standings(lib, []Activation{{Name: "pdf-fill", Condition: "docs/*.md"}}, session, anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	if got := standingNamed(t, standings, "pdf-fill").Reason; got != ReasonActive {
		t.Fatalf("pdf-fill reason = %v, want ReasonActive", got)
	}
	if hidden := Hidden(standings, map[string]bool{"pdf-fill": true}); len(hidden) != 0 {
		t.Fatalf("hidden = %v, want none", hidden)
	}
}

func TestStandingsHideASkillWhoseConditionIsAbsent(t *testing.T) {
	lib, _ := libraryWithSkills(t, "pdf-fill")
	standings, err := Standings(lib, []Activation{{Name: "pdf-fill", Condition: "docs/*.md"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	if got := standingNamed(t, standings, "pdf-fill").Reason; got != ReasonConditionUnmet {
		t.Fatalf("pdf-fill reason = %v, want ReasonConditionUnmet", got)
	}
}

func TestStandingsNeverMatchAConditionOutsideTheSessionDirectory(t *testing.T) {
	lib, _ := libraryWithSkills(t, "pdf-fill")
	root := t.TempDir()
	session := filepath.Join(root, "session")
	writeFile(t, filepath.Join(root, "secret.md"))
	standings, err := Standings(lib, []Activation{{Name: "pdf-fill", Condition: "../secret.md"}}, session, anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	if got := standingNamed(t, standings, "pdf-fill").Reason; got == ReasonActive {
		t.Fatalf("pdf-fill reason = %v, a path outside the session must not satisfy the condition", got)
	}
}

func TestStandingsKeepTheReadableSkillsWhenARecordIsCorrupt(t *testing.T) {
	lib, dir := libraryWithSkills(t, "pdf-fill", "web")
	if err := os.WriteFile(filepath.Join(dir, "web", "skill.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	standings, err := Standings(lib, []Activation{{Name: "pdf-fill"}, {Name: "web"}}, t.TempDir(), anyoneVisible)
	if err == nil {
		t.Fatal("a corrupt record must be reported")
	}
	if got := standingNamed(t, standings, "web").Reason; got != ReasonUnreadable {
		t.Fatalf("web reason = %v, want ReasonUnreadable", got)
	}
	if got := standingNamed(t, standings, "pdf-fill").Reason; got != ReasonActive {
		t.Fatalf("pdf-fill reason = %v, want ReasonActive despite the corrupt record", got)
	}
	if hidden := Hidden(standings, map[string]bool{"web": true, "pdf-fill": true}); !hidden["web"] || hidden["pdf-fill"] {
		t.Fatalf("hidden = %v, want the unreadable web hidden and pdf-fill shown", hidden)
	}
}

func TestStandingsAreSortedByName(t *testing.T) {
	lib, _ := libraryWithSkills(t, "zeta", "alpha", "mid")
	standings, err := Standings(lib, nil, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, standing := range standings {
		names = append(names, standing.Name)
	}
	if !slices.Equal(names, []string{"alpha", "mid", "zeta"}) {
		t.Fatalf("standings order = %v, want by name", names)
	}
}

func TestStandingsOfAnEmptyLibraryAreEmpty(t *testing.T) {
	lib, _ := openTemp(t)
	standings, err := Standings(lib, nil, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	if len(standings) != 0 || len(Hidden(standings, nil)) != 0 {
		t.Fatalf("standings = %v, want none", standings)
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func sortedKeys(set map[string]bool) []string {
	var keys []string
	for key := range set {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func TestNewActivationRefusesAConditionOutsideTheSessionDirectory(t *testing.T) {
	for _, when := range []string{"../docs", "/etc", ".", "docs/[", "a\x00b"} {
		if _, err := NewActivation("pdf-fill", when); !errors.Is(err, ErrCondition) {
			t.Fatalf("condition %q: err = %v, want ErrCondition", when, err)
		}
	}
}

func TestNewActivationKeepsACleanGlobCondition(t *testing.T) {
	got, err := NewActivation(" pdf-fill ", " ./docs/*.md ")
	if err != nil {
		t.Fatal(err)
	}
	if got != (Activation{Name: "pdf-fill", Condition: "docs/*.md"}) {
		t.Fatalf("activation = %+v, want the cleaned glob", got)
	}
}

func TestNewActivationRefusesAnEmptyName(t *testing.T) {
	if _, err := NewActivation("  ", ""); !errors.Is(err, ErrNoActivationName) {
		t.Fatalf("err = %v, want ErrNoActivationName", err)
	}
}

func anyoneVisible(Owner) bool {
	return true
}

func TestReadStandingsCarriesTheCauseOfAnUnknownConditionAndAnUnreadableRecord(t *testing.T) {
	lib, dir := libraryWithSkills(t, "pdf-fill", "web")
	if err := os.WriteFile(filepath.Join(dir, "web", "skill.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := filepath.Join(t.TempDir(), "session")
	if err := os.WriteFile(session, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	uses := []Activation{{Name: "pdf-fill", Condition: "ready.txt"}, {Name: "web"}}
	standings, err := ReadStandings(lib, uses, session, anyoneVisible)
	if err != nil {
		t.Fatalf("ReadStandings returned %v, want the causes carried by the standings", err)
	}
	if got := standingNamed(t, standings, "pdf-fill"); got.Reason != ReasonConditionUnknown || got.Cause == nil {
		t.Fatalf("pdf-fill standing = %+v, want ReasonConditionUnknown with its cause", got)
	}
	if got := standingNamed(t, standings, "web"); got.Reason != ReasonUnreadable || got.Cause == nil {
		t.Fatalf("web standing = %+v, want ReasonUnreadable with its cause", got)
	}
	if _, err := Standings(lib, uses, session, anyoneVisible); err == nil {
		t.Fatal("Standings must keep returning the causes, the library projection relies on them")
	}
}
