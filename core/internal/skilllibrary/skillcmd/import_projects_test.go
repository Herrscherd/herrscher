package skillcmd

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

func projectSkillRoot(t *testing.T, dir string) string {
	t.Helper()
	roots := skills.ProjectionRoots(dir)
	if len(roots) == 0 {
		t.Fatal("no projection root under the project folder")
	}
	return roots[0]
}

func TestImportListingLocatesSkillsInALocalProjectFolder(t *testing.T) {
	b := newBench(t)
	folder := t.TempDir()
	root := projectSkillRoot(t, folder)
	writeFile(t, filepath.Join(root, "pskill", skilllibrary.MarkdownFile), markdown("pskill", "A"), 0o600)
	b.folders = []ProjectFolder{{Project: "web", Dir: folder}}

	var rows []importRow
	b.decode(t, &rows, local, "import")
	found := slices.IndexFunc(rows, func(row importRow) bool { return row.Name == "pskill" })
	if found < 0 {
		t.Fatalf("listing = %+v, want the project skill listed", rows)
	}
	if rows[found].Project != "web" || rows[found].Root != root {
		t.Fatalf("row = %+v, want project web under %q", rows[found], root)
	}

	text := b.mustRun(t, local, "import")
	for _, want := range []string{"pskill · " + root + " · absent from the library", "(project web)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("listing = %q, want %q", text, want)
		}
	}
}

func TestImportListingOmitsAProjectFolderWithoutSkillsAndNamesNoProject(t *testing.T) {
	b := newBench(t)
	b.folders = []ProjectFolder{{Project: "empty", Dir: t.TempDir()}}

	var rows []importRow
	b.decode(t, &rows, local, "import")
	for _, row := range rows {
		if row.Project == "empty" {
			t.Fatalf("row = %+v, want no row for a project folder that is absent or empty", row)
		}
	}
	if text := b.mustRun(t, local, "import"); strings.Contains(text, "(project") {
		t.Fatalf("listing = %q, want no project named", text)
	}
}

func TestImportListingShowsARootSharedByTwoProjectsOnce(t *testing.T) {
	b := newBench(t)
	folder := t.TempDir()
	root := projectSkillRoot(t, folder)
	writeFile(t, filepath.Join(root, "shared", skilllibrary.MarkdownFile), markdown("shared", "A"), 0o600)
	b.folders = []ProjectFolder{{Project: "web", Dir: folder}, {Project: "api", Dir: folder}}

	var rows []importRow
	b.decode(t, &rows, local, "import")
	count := 0
	for _, row := range rows {
		if row.Name == "shared" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("listing has %d rows named shared, want one", count)
	}
}

func TestImportListingShowsAProjectRootAlreadyConfiguredOnce(t *testing.T) {
	b := newBench(t)
	folder := t.TempDir()
	root := projectSkillRoot(t, folder)
	writeFile(t, filepath.Join(root, "kept", skilllibrary.MarkdownFile), markdown("kept", "A"), 0o600)
	b.settings.Roots = []string{root}
	b.folders = []ProjectFolder{{Project: "web", Dir: folder}}

	var rows []importRow
	b.decode(t, &rows, local, "import")
	count := 0
	for _, row := range rows {
		if row.Name == "kept" {
			count++
			if row.Project != "" {
				t.Fatalf("row = %+v, want the configured root listed without a project", row)
			}
		}
	}
	if count != 1 {
		t.Fatalf("listing has %d rows named kept, want one", count)
	}
}

func TestImportByNameDoesNotSearchProjectFolders(t *testing.T) {
	b := newBench(t)
	folder := t.TempDir()
	root := projectSkillRoot(t, folder)
	writeFile(t, filepath.Join(root, "hidden", skilllibrary.MarkdownFile), markdown("hidden", "A"), 0o600)
	b.folders = []ProjectFolder{{Project: "web", Dir: folder}}

	if _, err := b.run(t, local, "import", "hidden"); err == nil {
		t.Fatal("import by name found a skill that only a project folder holds")
	}
}
