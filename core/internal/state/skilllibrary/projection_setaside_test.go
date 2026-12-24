package skilllibrary

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errManifestStopped = errors.New("manifest write stopped")

func writeText(t *testing.T, file, text string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func closeRoot(t *testing.T, root *os.Root) {
	t.Helper()
	if err := root.Close(); err != nil {
		t.Error(err)
	}
}

func openSessionCopies(t *testing.T, base string, record func(manifest) error) sessionCopies {
	t.Helper()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeRoot(t, root) })
	sess, err := root.OpenRoot("alpha")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeRoot(t, sess) })
	return sessionCopies{base: root, sess: sess, name: "alpha", held: alphaManifest(t, base), next: manifest{}, record: record}
}

func syncWithRecord(t *testing.T, lib *Library, base string, record func(manifest) error, names ...string) error {
	t.Helper()
	uses := make([]state.SkillActivation, 0, len(names))
	for _, name := range names {
		uses = append(uses, state.SkillActivation{Name: name})
	}
	standings, err := Standings(lib, uses, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	copies := openSessionCopies(t, base, record)
	_, syncErr := lib.syncSession(copies, projectionDirs(), standings)
	return errors.Join(syncErr, record(copies.next))
}

func keptText(t *testing.T, base, name string) string {
	t.Helper()
	return readText(t, filepath.Join(base, ".kept", "alpha", name, skillMarkdown))
}

func TestProjectionSetsAsideEachCopyOfTheSameNameUnderAFreeName(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, copyPath(base, "alpha", projectionDirs()[0], "web"), "first edit")
	writeText(t, copyPath(base, "alpha", projectionDirs()[1], "web"), "second edit")
	report := projectSession(t, lib, base, "alpha")
	if !slices.Equal(report.SetAside, []string{".kept/alpha/web-1", ".kept/alpha/web-2"}) {
		t.Fatalf("set aside = %v, want both copies under free names", report.SetAside)
	}
	edits := []string{keptText(t, base, "web-1"), keptText(t, base, "web-2")}
	if !slices.Contains(edits, "first edit") || !slices.Contains(edits, "second edit") {
		t.Fatalf("set aside copies = %q, want the two hand edits byte for byte", edits)
	}
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, copyPath(base, "alpha", projectionDirs()[0], "web"), "third edit")
	report = projectSession(t, lib, base, "alpha")
	if !slices.Equal(report.SetAside, []string{".kept/alpha/web-3"}) || keptText(t, base, "web-3") != "third edit" {
		t.Fatalf("second set aside = %v, want web-3 holding the third edit", report.SetAside)
	}
	if keptText(t, base, "web-1") == "third edit" || keptText(t, base, "web-2") == "third edit" {
		t.Fatal("an earlier set-aside copy was overwritten")
	}
}

func TestProjectionReactivatedSkillLeavesTheSetAsideCopyAlone(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, copyPath(base, "alpha", projectionDirs()[0], "web"), "hand edited")
	projectSession(t, lib, base, "alpha")
	report := projectSession(t, lib, base, "alpha", "web")
	reference := readText(t, copyPath(base, "alpha", projectionDirs()[1], "web"))
	if got := readText(t, copyPath(base, "alpha", projectionDirs()[0], "web")); got != reference {
		t.Fatalf("reactivated copy = %q, want the library's version", got)
	}
	if len(report.SetAside) != 0 || len(report.Diverged) != 0 {
		t.Fatalf("reactivation reported set aside %v, diverged %v", report.SetAside, report.Diverged)
	}
	if keptText(t, base, "web-1") != "hand edited" {
		t.Fatal("set-aside copy changed after reactivation")
	}
}

func TestProjectionSetsAsideASymlinkWithoutFollowingIt(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	copyDir := filepath.Join(base, "alpha", projectionDirs()[0], "web")
	if err := os.RemoveAll(copyDir); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside.md")
	writeText(t, target, "outside")
	if err := os.Symlink(target, copyDir); err != nil {
		t.Fatal(err)
	}
	report := projectSession(t, lib, base, "alpha")
	if !slices.Equal(report.SetAside, []string{".kept/alpha/web-1"}) {
		t.Fatalf("symlink not set aside, set aside = %v", report.SetAside)
	}
	info, err := os.Lstat(filepath.Join(base, ".kept", "alpha", "web-1"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("set-aside entry is not the symlink itself: mode %v", info.Mode())
	}
	if got := readText(t, target); got != "outside" {
		t.Fatalf("symlink target followed and changed: %q", got)
	}
}

func TestProjectionStoppedBetweenTheMoveAndTheManifestMovesNothingTwice(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, copyPath(base, "alpha", projectionDirs()[0], "web"), "hand edited")
	stop := func(manifest) error { return errManifestStopped }
	if err := syncWithRecord(t, lib, base, stop); !errors.Is(err, errManifestStopped) {
		t.Fatalf("err = %v, want the stop between move and manifest reported", err)
	}
	if keptText(t, base, "web-1") != "hand edited" {
		t.Fatal("the move did not happen before the stop")
	}
	report := projectSession(t, lib, base, "alpha")
	if len(report.SetAside) != 0 || len(report.Diverged) != 0 {
		t.Fatalf("resumed sync moved again: set aside %v, diverged %v", report.SetAside, report.Diverged)
	}
	entries, err := os.ReadDir(filepath.Join(base, ".kept", "alpha"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || keptText(t, base, "web-1") != "hand edited" {
		t.Fatalf("set-aside directory holds %d entries, want the single hand-edited copy", len(entries))
	}
}

func TestProjectionRetriesASetAsideWhoseMoveFailed(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	edited := copyPath(base, "alpha", projectionDirs()[0], "web")
	writeText(t, edited, "hand edited")
	writeText(t, filepath.Join(base, ".kept"), "a file, not a directory")
	if _, err := lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, nil); err == nil {
		t.Fatal("the failed move was not reported")
	}
	if got := readText(t, edited); got != "hand edited" {
		t.Fatalf("copy moved although the move failed: %q", got)
	}
	if _, held := alphaManifest(t, base)[path.Join(testSkillsDir(), "web")]; !held {
		t.Fatal("manifest forgot a copy whose move failed, so the retry cannot happen")
	}
	if err := os.Remove(filepath.Join(base, ".kept")); err != nil {
		t.Fatal(err)
	}
	report := projectSession(t, lib, base, "alpha")
	if !slices.Equal(report.SetAside, []string{".kept/alpha/web-1"}) || keptText(t, base, "web-1") != "hand edited" {
		t.Fatalf("retry set aside %v, want the hand-edited copy moved on the next turn", report.SetAside)
	}
}

func TestProjectionRefusesAManifestWriteBeforeTheCopyIsPlaced(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	v1Body := string(bodyNamed("web", "v1")["SKILL.md"].Data)
	v2Body := string(bodyNamed("web", "v2")["SKILL.md"].Data)
	v1 := webDigest(t, lib)
	addWebV2(t, lib)
	refuse := func(manifest) error { return errManifestStopped }
	if err := syncWithRecord(t, lib, base, refuse, "web"); !errors.Is(err, errManifestStopped) {
		t.Fatalf("err = %v, want the refused manifest write reported", err)
	}
	if got := readText(t, copyPath(base, "alpha", projectionDirs()[0], "web")); got != v1Body {
		t.Fatalf("old copy changed although its manifest write was refused: %q", got)
	}
	held := alphaManifest(t, base)[path.Join(testSkillsDir(), "web")]
	if held.Digest != v1.Digest || held.Pending != nil {
		t.Fatalf("manifest = %+v after a refused write, want the old copy recorded unchanged", held)
	}
	projectSession(t, lib, base, "alpha", "web")
	if got := readText(t, copyPath(base, "alpha", projectionDirs()[0], "web")); got != v2Body {
		t.Fatalf("next turn did not bring the copy to version 2: %q", got)
	}
}
