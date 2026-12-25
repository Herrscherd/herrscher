package skilllibrary

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/internal/filelock"
)

func projectAs(t *testing.T, lib *Library, base, incarnation string) ProjectionReport {
	t.Helper()
	report, err := lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Incarnation: incarnation, Dirs: projectionDirs()}, activeWeb(t, lib))
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestANewIncarnationSetsAsideTheChangedCopyOfTheOldOne(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectAs(t, lib, base, "inc_old")
	writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), "hand edited")
	report := projectAs(t, lib, base, "inc_new")
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got == "hand edited" {
		t.Fatal("the old incarnation's changed copy is loaded by the new session")
	}
	if got := keptText(t, base, "web-1"); got != "hand edited" {
		t.Fatalf("the old incarnation's changed copy set aside as %q, want the hand edit byte for byte", got)
	}
	if !slices.Contains(report.SetAside, ".kept/alpha/web-1") {
		t.Fatalf("set aside = %v, want the kept copy reported", report.SetAside)
	}
}

func TestANewIncarnationKeepsTheChangedCopyOfTheOldOneWhenItsRetirementFailedEarlier(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectAs(t, lib, base, "inc_old")
	writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), "hand edited")
	writeText(t, filepath.Join(base, ".kept"), "blocks the kept directory")
	if _, err := RetireProjection(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}); !errors.Is(err, ErrPathNotDirectory) {
		t.Fatalf("retirement err = %v, want ErrPathNotDirectory", err)
	}
	if err := os.Remove(filepath.Join(base, ".kept")); err != nil {
		t.Fatal(err)
	}
	report := projectAs(t, lib, base, "inc_new")
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got == "hand edited" {
		t.Fatal("the failed retirement's changed copy is loaded by the new session")
	}
	if got := keptText(t, base, "web-1"); got != "hand edited" {
		t.Fatalf("the changed copy kept as %q, want the hand edit byte for byte", got)
	}
	if !slices.Contains(report.SetAside, ".kept/alpha/web-1") {
		t.Fatalf("set aside = %v, want the kept copy reported", report.SetAside)
	}
}

func TestAFailedReplacementReturnsItsErrorAndTheNextTourProjects(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectAs(t, lib, base, "inc_old")
	if err := os.RemoveAll(filepath.Join(base, "alpha")); err != nil {
		t.Fatal(err)
	}
	writeText(t, filepath.Join(base, "alpha"), "a file where the session directory was")
	standings := activeWeb(t, lib)
	report, err := lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Incarnation: "inc_new", Dirs: projectionDirs()}, standings)
	if err == nil {
		t.Fatal("err = nil, want the failed replacement returned")
	}
	if !slices.Contains(report.SetAside, ".kept/alpha/alpha-1") {
		t.Fatalf("set aside = %v, want the blocking entry reported", report.SetAside)
	}
	if got := readText(t, filepath.Join(base, ".kept", "alpha", "alpha-1")); got != "a file where the session directory was" {
		t.Fatalf("set-aside entry kept as %q", got)
	}
	projectAs(t, lib, base, "inc_new")
	if _, err := os.Stat(copyPath(base, "alpha", testSkillsDir(), "web")); err != nil {
		t.Fatalf("the next tour did not project the skill, stat err = %v", err)
	}
}

func TestALateRetirementOfAnIncarnationReplacedBeforeItTouchesNothing(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectAs(t, lib, base, "inc_old")
	projectAs(t, lib, base, "inc_new")
	before := readText(t, copyPath(base, "alpha", testSkillsDir(), "web"))
	live := Projection{Base: base, Session: "alpha", Dirs: projectionDirs(), Live: func() (bool, error) { return true, nil }}
	report, err := RetireProjection(context.Background(), live)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.SetAside) != 0 {
		t.Fatalf("late retirement set aside %v, want nothing", report.SetAside)
	}
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got != before {
		t.Fatal("late retirement changed the replacing session's copy")
	}
	if _, err := os.Lstat(filepath.Join(base, ".manifest-alpha.json")); err != nil {
		t.Fatalf("late retirement removed the replacing session's manifest: %v", err)
	}
}

func TestTheSameIncarnationKeepsAChangedCopyInPlace(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectAs(t, lib, base, "inc_same")
	writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), "hand edited")
	report := projectAs(t, lib, base, "inc_same")
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got != "hand edited" {
		t.Fatalf("the same incarnation's changed copy = %q, want it kept in place", got)
	}
	if !slices.Contains(report.Diverged, path.Join(testSkillsDir(), "web")) {
		t.Fatalf("diverged = %v, want the changed copy reported", report.Diverged)
	}
	if len(report.SetAside) != 0 {
		t.Fatalf("set aside = %v, want nothing", report.SetAside)
	}
}

func TestRetireAbandonedBoundsALockHeldByOneSessionAndRetiresTheRest(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	projectSession(t, lib, base, "beta", "web")
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeRoot(t, root) })
	unlock, err := filelock.AcquireIn(context.Background(), root, ".lock-alpha")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	outcomes, err := RetireAbandoned(context.Background(), base, projectionDirs(), func(string) bool { return false }, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("listing error = %v, want none", err)
	}
	if got := retiredNames(outcomes); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("retired = %v, want only beta", got)
	}
	var alphaErr error
	for _, outcome := range outcomes {
		if outcome.Session == "alpha" {
			alphaErr = outcome.Err
		}
	}
	if !errors.Is(alphaErr, context.DeadlineExceeded) {
		t.Fatalf("alpha err = %v, want the bound's deadline", alphaErr)
	}
	assertGone(t, filepath.Join(base, "beta"))
}
