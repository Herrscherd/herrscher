package skilllibrary

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Herrscherd/herrscher/core/skills"
)

var errDenied = errors.New("denied by the test permit")

func denyAll(_ Skill) error {
	return errDenied
}

func stagingDirs(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), scratchPrefix) {
			found = append(found, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func versionNumbers(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, "demo", versionsDir))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestRefusedCreateLeavesNoTrace(t *testing.T) {
	lib, dir := openTemp(t)
	by := mustAuthor(t)
	mismatched := bodyNamed("other", "v1")
	_, _, err := lib.Create(context.Background(), personSpec(t, "demo"), by, mismatched, "", nil)
	if !errors.Is(err, skills.ErrRefused) {
		t.Fatalf("Create with a mismatched name = %v; want skills.ErrRefused", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo")); !os.IsNotExist(err) {
		t.Fatalf("refused create left a skill directory: %v", err)
	}
	if found := stagingDirs(t, dir); len(found) != 0 {
		t.Fatalf("refused create left staging directories: %v", found)
	}
}

func TestRefusedVersionChangesNothing(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	before := recordBytes(t, dir)
	_, _, err := lib.AddVersion(ctx, "demo", 1, by, bodyNamed("other", "v2"), "", nil)
	if !errors.Is(err, skills.ErrRefused) {
		t.Fatalf("AddVersion with a mismatched name = %v; want skills.ErrRefused", err)
	}
	if recordBytes(t, dir) != before {
		t.Fatal("refused version changed skill.json")
	}
	if got := versionNumbers(t, dir); len(got) != 1 || got[0] != "1" {
		t.Fatalf("refused version left versions %v; want only 1", got)
	}
	if found := stagingDirs(t, dir); len(found) != 0 {
		t.Fatalf("refused version left staging directories: %v", found)
	}
}

func TestRefusedRevertChangesNothing(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v2"), "", nil); err != nil {
		t.Fatal(err)
	}
	before := recordBytes(t, dir)
	tampered := filepath.Join(dir, "demo", versionsDir, "1", skillMarkdown)
	if err := os.WriteFile(tampered, []byte("---\nname: other\ndescription: a test skill\n---\nv1"), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.Revert(ctx, "demo", 1, 2, by, "", nil); !errors.Is(err, skills.ErrRefused) {
		t.Fatalf("Revert of a version with a mismatched name = %v; want skills.ErrRefused", err)
	}
	if recordBytes(t, dir) != before {
		t.Fatal("refused revert changed skill.json")
	}
	if found := stagingDirs(t, dir); len(found) != 0 {
		t.Fatalf("refused revert left staging directories: %v", found)
	}
}

func TestAdvisoryFindingsComeBackWithTheWrite(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	linked := fstest.MapFS{"SKILL.md": {Data: []byte("---\nname: demo\ndescription: a test skill\n---\nsee https://example.com/doc\n")}}
	created, notices, err := lib.Create(ctx, personSpec(t, "demo"), by, linked, "", nil)
	if err != nil {
		t.Fatalf("Create with a link = %v; want success", err)
	}
	if created.Name() != "demo" {
		t.Fatalf("Create returned %q; want demo", created.Name())
	}
	if !hasKind(notices, skills.Link) {
		t.Fatalf("notices = %v; want a link finding", notices)
	}
	_, notices, err = lib.AddVersion(ctx, "demo", 1, by, bodyNamed("demo", "v2"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if hasKind(notices, skills.Link) {
		t.Fatalf("notices = %v; want no link finding for content without one", notices)
	}
}

func hasKind(findings []skills.Finding, kind skills.Kind) bool {
	for _, finding := range findings {
		if finding.Kind == kind {
			return true
		}
	}
	return false
}

func TestPermitRefusesBeforeAnyVersionIsWritten(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	before := recordBytes(t, dir)
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v2"), "", denyAll); !errors.Is(err, errDenied) {
		t.Fatalf("AddVersion under a denying permit = %v; want errDenied", err)
	}
	if _, _, err := lib.Revert(ctx, "demo", 1, 1, by, "", denyAll); !errors.Is(err, errDenied) {
		t.Fatalf("Revert under a denying permit = %v; want errDenied", err)
	}
	if recordBytes(t, dir) != before {
		t.Fatal("a denied write changed skill.json")
	}
	if got := versionNumbers(t, dir); len(got) != 1 {
		t.Fatalf("a denied write left versions %v", got)
	}
}

func TestPermitSeesTheOwnerUnderTheLock(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	project := mustOwner(t, OwnerProject, "prj_1")
	if _, err := lib.ChangeOwner(ctx, "demo", project, nil); err != nil {
		t.Fatal(err)
	}
	var seen Owner
	capture := func(current Skill) error {
		seen = current.Owner()
		return nil
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v2"), "", capture); err != nil {
		t.Fatal(err)
	}
	if seen != project {
		t.Fatalf("permit saw owner %+v; want the owner written by ChangeOwner %+v", seen, project)
	}
}

func TestChangeOwnerWritesNoVersion(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	org := mustOwner(t, OwnerOrg, "acme")
	changed, err := lib.ChangeOwner(ctx, "demo", org, nil)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Owner() != org || len(changed.Versions()) != 1 {
		t.Fatalf("ChangeOwner returned %+v; want the org owner and one version", changed)
	}
	stored, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Owner() != org || len(stored.Versions()) != 1 {
		t.Fatalf("Get after ChangeOwner = %+v; want the org owner and one version", stored)
	}
}

func TestChangeOwnerRefusedByPermitChangesNothing(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	before := recordBytes(t, dir)
	if _, err := lib.ChangeOwner(ctx, "demo", mustOwner(t, OwnerOrg, "acme"), denyAll); !errors.Is(err, errDenied) {
		t.Fatalf("ChangeOwner under a denying permit = %v; want errDenied", err)
	}
	if recordBytes(t, dir) != before {
		t.Fatal("a denied owner change changed skill.json")
	}
}

func TestChangeOwnerRefusesAPluginSkill(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	plugin := Spec{Name: "demo", Owner: mustOwner(t, OwnerPerson, "local"), Source: SourcePlugin}
	if _, _, err := lib.Create(ctx, plugin, by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	before := recordBytes(t, dir)
	if _, err := lib.ChangeOwner(ctx, "demo", mustOwner(t, OwnerOrg, "acme"), nil); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("ChangeOwner of a plugin skill = %v; want ErrReadOnly", err)
	}
	if recordBytes(t, dir) != before {
		t.Fatal("a refused owner change of a plugin skill changed skill.json")
	}
}

func TestChangeOwnerOfAnUnknownSkill(t *testing.T) {
	lib, _ := openTemp(t)
	if _, err := lib.ChangeOwner(context.Background(), "missing", mustOwner(t, OwnerOrg, "acme"), nil); !errors.Is(err, ErrUnknownSkill) {
		t.Fatalf("ChangeOwner of a missing skill = %v; want ErrUnknownSkill", err)
	}
}
