package skilllibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func webDigest(t *testing.T, lib *Library) Copy {
	t.Helper()
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	return Copy{Version: standings[0].Current.Number, Digest: standings[0].Current.Digest}
}

func alphaManifest(t *testing.T, base string) manifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(base, fmt.Sprintf(projectionRecordFmt, "alpha")))
	if err != nil {
		t.Fatal(err)
	}
	var rec projectionRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	return rec.Copies
}

func writeProjectionManifest(t *testing.T, base, session string, held manifest) {
	t.Helper()
	data, err := json.Marshal(projectionRecord{Copies: held})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, fmt.Sprintf(projectionRecordFmt, session)), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

type projectionStop struct {
	removesCopies bool
	placesNew     bool
}

func removeWebCopies(t *testing.T, base string) {
	t.Helper()
	for _, dir := range projectionDirs() {
		if err := os.RemoveAll(filepath.Join(base, "alpha", dir, "web")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProjectionRecognisesACopyWhoseWriteStoppedAtAnyStep(t *testing.T) {
	stops := map[string]projectionStop{
		"before the old copy is removed":      {},
		"between the removal and the rename":  {removesCopies: true},
		"between the rename and the manifest": {placesNew: true},
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			lib, _ := libraryWithSkills(t, "web")
			base := projectionBase(t)
			projectSession(t, lib, base, "alpha", "web")
			v1 := webDigest(t, lib)
			addWebV2(t, lib)
			v2 := webDigest(t, lib)
			if stop.placesNew {
				projectSession(t, lib, base, "alpha", "web")
			}
			writePendingManifest(t, base, v1, v2)
			if stop.removesCopies {
				removeWebCopies(t, base)
			}
			assertRecoveredTo(t, lib, base, name, v2)
			assertUpdatedAndDeactivated(t, lib, base, name)
		})
	}
}

func writePendingManifest(t *testing.T, base string, v1, v2 Copy) {
	t.Helper()
	held := make(manifest)
	for _, dir := range projectionDirs() {
		held[filepath.ToSlash(filepath.Join(dir, "web"))] = Copy{Version: v1.Version, Digest: v1.Digest, Pending: &v2}
	}
	writeProjectionManifest(t, base, "alpha", held)
}

func assertRecoveredTo(t *testing.T, lib *Library, base, name string, v2 Copy) {
	t.Helper()
	report := projectSession(t, lib, base, "alpha", "web")
	if len(report.Diverged) != 0 {
		t.Fatalf("a copy stopped %s is taken for a hand-changed one: %v", name, report.Diverged)
	}
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got != string(bodyNamed("web", "v2")["SKILL.md"].Data) {
		t.Fatalf("copy not brought to version 2 after a stop %s: %q", name, got)
	}
	for key, copied := range alphaManifest(t, base) {
		if copied.Digest != v2.Digest || copied.Pending != nil {
			t.Fatalf("manifest entry %s after the stop = %+v, want version 2 recorded in place", key, copied)
		}
	}
}

func assertUpdatedAndDeactivated(t *testing.T, lib *Library, base, name string) {
	t.Helper()
	if _, _, err := lib.AddVersion(context.Background(), "web", 2, mustAuthor(t), bodyNamed("web", "v3"), "", nil); err != nil {
		t.Fatal(err)
	}
	report := projectSession(t, lib, base, "alpha", "web")
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got != string(bodyNamed("web", "v3")["SKILL.md"].Data) || len(report.Diverged) != 0 {
		t.Fatalf("update after a stop %s: copy %q, diverged %v", name, got, report.Diverged)
	}
	report = projectSession(t, lib, base, "alpha")
	if _, err := os.Stat(filepath.Join(base, "alpha", testSkillsDir(), "web")); !errors.Is(err, fs.ErrNotExist) || len(report.Diverged) != 0 {
		t.Fatalf("deactivation after a stop %s: stat err %v, diverged %v", name, err, report.Diverged)
	}
}

func TestProjectionReportsAnUnmanagedEntryInADeclaredDirectoryAndKeepsIt(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha")
	orphan := filepath.Join(base, "alpha", testSkillsDir(), "orphan")
	if err := os.MkdirAll(orphan, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphan, "SKILL.md"), []byte("agent made"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := projectSession(t, lib, base, "alpha")
	if !slices.Contains(report.Diverged, ".testbackend/skills/orphan") {
		t.Fatalf("unmanaged entry not reported, diverged = %v", report.Diverged)
	}
	if got := readText(t, filepath.Join(orphan, "SKILL.md")); got != "agent made" {
		t.Fatalf("unmanaged entry changed: %q", got)
	}
}

func TestProjectionOfACorruptCurrentVersionRemovesTheIntactCopy(t *testing.T) {
	lib, dir := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	addWebV2(t, lib)
	tampered := filepath.Join(dir, "web", versionsDir, "2", MarkdownFile)
	if err := os.WriteFile(tampered, []byte("---\nname: web\ndescription: web skill\n---\ntampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	_, err = lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, standings)
	if corrupt, ok := errors.AsType[*CorruptError](err); !ok || !errors.Is(err, ErrDigestMismatch) || corrupt.Skill != "web" {
		t.Fatalf("err = %v, want the corrupt current version reported", err)
	}
	if _, statErr := os.Stat(filepath.Join(base, "alpha", testSkillsDir(), "web")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("intact copy kept for a skill whose current version is corrupt, stat err = %v", statErr)
	}
	if _, ok := alphaManifest(t, base)[".testbackend/skills/web"]; ok {
		t.Fatal("manifest still records the copy removed for a corrupt version")
	}
}

func TestProjectionOfACorruptCurrentVersionSetsAsideAHandEditedCopy(t *testing.T) {
	lib, dir := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	edited := copyPath(base, "alpha", testSkillsDir(), "web")
	if err := os.WriteFile(edited, []byte("hand edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	addWebV2(t, lib)
	tampered := filepath.Join(dir, "web", versionsDir, "2", MarkdownFile)
	if err := os.WriteFile(tampered, []byte("---\nname: web\ndescription: web skill\n---\ntampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	report, err := lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, standings)
	if !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("err = %v, want the corrupt current version reported", err)
	}
	if _, statErr := os.Lstat(edited); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("hand-edited copy still in the provider's directory, stat err = %v", statErr)
	}
	if got := readText(t, filepath.Join(base, ".kept", "alpha", "web-1", MarkdownFile)); got != "hand edited" {
		t.Fatalf("hand-edited copy not set aside byte for byte: %q", got)
	}
	if !slices.Contains(report.SetAside, ".kept/alpha/web-1") || len(report.Diverged) != 0 {
		t.Fatalf("set aside = %v, diverged = %v", report.SetAside, report.Diverged)
	}
}

func TestProjectionOfACorruptCurrentVersionSetsAsideACopyThatHoldsALink(t *testing.T) {
	lib, dir := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	outside := filepath.Join(t.TempDir(), "outside.md")
	writeText(t, outside, "outside")
	linkInCopy(t, base, outside)
	addWebV2(t, lib)
	writeText(t, filepath.Join(dir, "web", versionsDir, "2", MarkdownFile), "---\nname: web\ndescription: web skill\n---\ntampered")
	report, err := projectRaw(lib, base, activeWeb(t, lib))
	if !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("err = %v, want the corrupt current version reported", err)
	}
	if _, statErr := os.Lstat(copyDirOf(base)); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("modified copy still in the provider's directory, stat err = %v", statErr)
	}
	if !slices.Equal(report.SetAside, []string{".kept/alpha/web-1"}) || len(report.Diverged) != 0 {
		t.Fatalf("set aside = %v, diverged = %v", report.SetAside, report.Diverged)
	}
	if got := readText(t, outside); got != "outside" {
		t.Fatalf("link target changed: %q", got)
	}
}

func TestProjectionDropsTheManifestEntryOfADeactivatedSkill(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	projectSession(t, lib, base, "alpha")
	if held := alphaManifest(t, base); len(held) != 0 {
		t.Fatalf("manifest still records %v after the skill was deactivated", held)
	}
}

func TestProjectionRefusesASessionDirectoryThatIsAFile(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "alpha"), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, nil)
	if !errors.Is(err, ErrPathNotDirectory) {
		t.Fatalf("err = %v, want ErrPathNotDirectory for a session directory that is a file", err)
	}
}

func TestProjectionRecognisesAnInterruptedCopyWhenTheLibraryMovedOn(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	v1 := webDigest(t, lib)
	addWebV2(t, lib)
	v2 := webDigest(t, lib)
	projectSession(t, lib, base, "alpha", "web")
	writePendingManifest(t, base, v1, v2)
	if _, _, err := lib.AddVersion(context.Background(), "web", 2, mustAuthor(t), bodyNamed("web", "v3"), "", nil); err != nil {
		t.Fatal(err)
	}
	report := projectSession(t, lib, base, "alpha", "web")
	if len(report.Diverged) != 0 {
		t.Fatalf("version 2 interrupted before the manifest is taken for a hand-changed copy: %v", report.Diverged)
	}
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got != string(bodyNamed("web", "v3")["SKILL.md"].Data) {
		t.Fatalf("copy not brought to version 3 after an interrupted version 2: %q", got)
	}
}

func TestProjectionRecordsTheIntentBeforeTheCopyIsPlaced(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	addWebV2(t, lib)
	v2 := webDigest(t, lib)
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	intent := manifest{}
	calls := 0
	record := func(current manifest) error {
		calls++
		if calls > 1 {
			return errors.New("stop after the first copy is placed")
		}
		for key, copied := range current {
			intent[key] = copied
		}
		return nil
	}
	copies := openSessionCopies(t, base, record)
	if _, err := lib.syncSession(copies, projectionDirs(), standings); err == nil {
		t.Fatal("the stop after the first copy was not reported")
	}
	if len(intent) == 0 {
		t.Fatal("no intent recorded before the copy was placed")
	}
	for key, copied := range intent {
		if copied.Pending == nil || copied.Pending.Digest != v2.Digest {
			t.Fatalf("intent for %s = %+v, want version 2 pending before the copy is placed", key, copied)
		}
	}
}
