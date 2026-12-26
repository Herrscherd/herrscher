package skilllibrary

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func unreadableConditionDir(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "not-a-directory")
	writeText(t, file, "x")
	return file
}

func conditionalWeb(t *testing.T, lib *Library, dir string, visible func(Owner) bool) []Standing {
	t.Helper()
	standings, err := Standings(lib, []Activation{{Name: "web", Condition: "*.md"}}, dir, visible)
	if err != nil {
		t.Logf("standings reported: %v", err)
	}
	return standings
}

func TestStandingsReportsAConditionThatCannotBeReadAsUnknown(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	standings, err := Standings(lib, []Activation{{Name: "web", Condition: "*.md"}}, unreadableConditionDir(t), anyoneVisible)
	if err == nil {
		t.Fatal("err = nil, want the unreadable condition reported")
	}
	if len(standings) != 1 || standings[0].Reason != ReasonConditionUnknown {
		t.Fatalf("standings = %+v, want one standing with ReasonConditionUnknown", standings)
	}
}

func TestStandingsHidesAnInvisibleSkillWithoutReadingItsCondition(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	standings, err := Standings(lib, []Activation{{Name: "web", Condition: "*.md"}}, unreadableConditionDir(t), func(Owner) bool { return false })
	if err != nil {
		t.Fatalf("err = %v, want none: an invisible skill's condition is not read", err)
	}
	if len(standings) != 1 || standings[0].Reason != ReasonNotVisible {
		t.Fatalf("standings = %+v, want ReasonNotVisible", standings)
	}
}

func TestHiddenKeepsASkillWhoseConditionCannotBeRead(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	cited := map[string]bool{"web": true}
	if hidden := Hidden(conditionalWeb(t, lib, unreadableConditionDir(t), anyoneVisible), cited); len(hidden) != 0 {
		t.Fatalf("hidden = %v, want none while the condition is unknown", hidden)
	}
	if hidden := Hidden(conditionalWeb(t, lib, t.TempDir(), anyoneVisible), cited); !hidden["web"] {
		t.Fatalf("hidden = %v, want web once its condition is read as unmet", hidden)
	}
}

func TestProjectionKeepsTheCopiesOfASkillWhoseConditionCannotBeRead(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	edited := copyPath(base, "alpha", testSkillsDir(), "web")
	writeText(t, edited, "hand edited")
	report, err := projectRaw(lib, base, conditionalWeb(t, lib, unreadableConditionDir(t), anyoneVisible))
	if err != nil {
		t.Fatalf("err = %v, want none while the condition is unknown", err)
	}
	if len(report.Diverged) != 0 || len(report.SetAside) != 0 {
		t.Fatalf("report = %+v, want the copies left as they are", report)
	}
	if got := readText(t, edited); got != "hand edited" {
		t.Fatalf("hand-edited copy changed: %q", got)
	}
	if _, ok := alphaManifest(t, base)[copyKeyOf()]; !ok {
		t.Fatal("manifest forgot the copy of a skill whose condition is unknown")
	}
	if _, err := os.Stat(copyDirOf(base)); err != nil {
		t.Fatalf("clean copy removed: %v", err)
	}
}

func TestProjectionDropsTheCopiesOfAnInvisibleSkillEvenWhenItsConditionCannotBeRead(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	report, err := projectRaw(lib, base, conditionalWeb(t, lib, unreadableConditionDir(t), func(Owner) bool { return false }))
	if err != nil {
		t.Fatalf("err = %v, want none", err)
	}
	if len(report.Diverged) != 0 {
		t.Fatalf("diverged = %v, want none", report.Diverged)
	}
	if _, statErr := os.Lstat(copyDirOf(base)); !os.IsNotExist(statErr) {
		t.Fatalf("copy of an invisible skill still in place, stat err = %v", statErr)
	}
	if _, ok := alphaManifest(t, base)[copyKeyOf()]; ok {
		t.Fatal("manifest still holds the copy of an invisible skill")
	}
}

func TestProjectionReportsNoVersionForACopyItCouldNotPlace(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in every directory")
	}
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	parent := filepath.Dir(copyDirOf(base))
	if err := os.MkdirAll(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(parent, 0o700); err != nil {
			t.Errorf("restore %s: %v", parent, err)
		}
	})
	report, err := projectRaw(lib, base, activeWeb(t, lib))
	if err == nil {
		t.Fatal("err = nil, want the refused placement reported")
	}
	if version, ok := report.Placed["web"]; ok {
		t.Fatalf("Placed[web] = %d, want no version for a copy that is not there", version)
	}
}

func TestProjectionReportsTheVersionInPlaceWhenTheNextOneCannotBeStaged(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	standings := activeWeb(t, lib)
	standings[0].Current.Number = 2
	standings[0].Current.Digest = "missing"
	report, err := projectRaw(lib, base, standings)
	if !errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("err = %v, want ErrUnknownVersion", err)
	}
	if version := report.Placed["web"]; version != 1 {
		t.Fatalf("Placed[web] = %d, want the version 1 still in place", version)
	}
}
