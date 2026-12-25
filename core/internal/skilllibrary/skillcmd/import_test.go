package skillcmd

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

func TestImportCopiesTheBytesAndExecBitsAndLeavesTheSourceAlone(t *testing.T) {
	b := newBench(t)
	parent := t.TempDir()
	writeFile(t, filepath.Join(parent, "notes", skilllibrary.MarkdownFile), markdown("notes", "write things down"), 0o600)
	writeFile(t, filepath.Join(parent, "notes", "scripts", "run.sh"), "echo hi\n", 0o755)
	writeFile(t, filepath.Join(parent, "notes", "annex.md"), "annex\n", 0o600)
	before := snapshot(t, parent)

	text := b.mustRun(t, local, "import", "notes", "--from="+parent)
	if !strings.Contains(text, "notes") || !strings.Contains(text, "not modified") {
		t.Fatalf("import = %q, want the name and the untouched source", text)
	}
	if got := snapshot(t, parent); !maps.Equal(got, before) {
		t.Fatalf("source folder changed: %v, was %v", got, before)
	}
	content, err := b.library.OpenVersion("notes", 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := content.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	for rel, want := range map[string]string{skilllibrary.MarkdownFile: markdown("notes", "write things down"), "annex.md": "annex\n", "scripts/run.sh": "echo hi\n"} {
		got, readErr := fs.ReadFile(content.FS(), rel)
		if readErr != nil || string(got) != want {
			t.Fatalf("%s in the library = %q, %v; want %q", rel, got, readErr, want)
		}
	}
	info, err := fs.Stat(content.FS(), "scripts/run.sh")
	if err != nil || info.Mode()&0o100 == 0 {
		t.Fatalf("run.sh lost its exec bit: %v, %v", info, err)
	}
	skill, err := b.library.Get("notes")
	if err != nil || skill.Source() != skilllibrary.SourceImported {
		t.Fatalf("source = %v, %v; want imported", skill.Source(), err)
	}
}

func TestImportRefusedByTheChecksWritesNothing(t *testing.T) {
	b := newBench(t)
	parent := t.TempDir()
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	writeFile(t, filepath.Join(parent, "plain", skilllibrary.MarkdownFile), "no frontmatter here", 0o600)
	before := snapshot(t, parent)
	tree := snapshot(t, b.root)

	if _, err := b.run(t, local, "import", "plain", "--from="+parent); err == nil {
		t.Fatal("import of a refused skill succeeded")
	}
	if got := snapshot(t, b.root); !maps.Equal(got, tree) {
		t.Fatalf("library changed: %v, was %v", got, tree)
	}
	if got := snapshot(t, parent); !maps.Equal(got, before) {
		t.Fatal("source folder changed after a refusal")
	}
}

func TestImportRefusesATakenNameAndNeverAddsAVersion(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "library"))
	parent := t.TempDir()
	writeFile(t, filepath.Join(parent, "notes", skilllibrary.MarkdownFile), markdown("notes", "disk"), 0o600)

	if _, err := b.run(t, local, "import", "notes", "--from="+parent); err == nil {
		t.Fatal("import over a taken name succeeded")
	}
	skill, err := b.library.Get("notes")
	if err != nil || len(skill.Versions()) != 1 {
		t.Fatalf("taken name gained versions: %v, %v", skill.Versions(), err)
	}
}

func TestImportRefusesALinkInTheSource(t *testing.T) {
	b := newBench(t)
	parent := t.TempDir()
	writeFile(t, filepath.Join(parent, "linked", skilllibrary.MarkdownFile), markdown("linked", "body"), 0o600)
	if err := os.Symlink("/etc/hostname", filepath.Join(parent, "linked", "leak")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.run(t, local, "import", "linked", "--from="+parent); err == nil {
		t.Fatal("import of a skill holding a link succeeded")
	}
	if _, err := b.library.Get("linked"); err == nil {
		t.Fatal("a refused import left a skill behind")
	}
}

func TestImportIsRefusedToANonLocalPerson(t *testing.T) {
	b := newBench(t)
	parent := t.TempDir()
	writeFile(t, filepath.Join(parent, "notes", skilllibrary.MarkdownFile), markdown("notes", "body"), 0o600)
	if _, err := b.run(t, alice, "import", "notes", "--from="+parent); err == nil {
		t.Fatal("a non-local person imported from a folder")
	}
	if _, err := b.library.Get("notes"); err == nil {
		t.Fatal("a refused import left a skill behind")
	}
}

func TestImportListingNamesEachStateWithoutWriting(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "same", "--body="+markdown("same", "A"))
	b.mustRun(t, local, "create", "older", "--body="+markdown("older", "A"))
	b.mustRun(t, local, "edit", "older", "--body="+markdown("older", "B"))
	b.mustRun(t, local, "create", "diverged", "--body="+markdown("diverged", "B"))
	b.mustRun(t, alice, "create", "taken", "--body="+markdown("taken", "A"))

	parent := t.TempDir()
	writeFile(t, filepath.Join(parent, "fresh", skilllibrary.MarkdownFile), markdown("fresh", "C"), 0o600)
	writeFile(t, filepath.Join(parent, "same", skilllibrary.MarkdownFile), markdown("same", "A"), 0o600)
	writeFile(t, filepath.Join(parent, "older", skilllibrary.MarkdownFile), markdown("older", "A"), 0o600)
	writeFile(t, filepath.Join(parent, "diverged", skilllibrary.MarkdownFile), markdown("diverged", "C"), 0o600)
	writeFile(t, filepath.Join(parent, "taken", skilllibrary.MarkdownFile), markdown("taken", "A"), 0o600)
	writeFile(t, filepath.Join(parent, "broken", skilllibrary.MarkdownFile), "no frontmatter", 0o600)
	writeFile(t, filepath.Join(parent, "shipped", skilllibrary.MarkdownFile), markdown("shipped", "D"), 0o600)
	writeFile(t, filepath.Join(parent, ".herrscher-shipped.json"), `{"shipped":{"digest":"d"}}`, 0o600)
	if err := os.Symlink("/etc/hostname", filepath.Join(parent, "linked")); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, b.root)

	text := b.mustRun(t, local, "import", "--from="+parent)
	for _, want := range []string{
		"fresh · " + parent + " · absent from the library",
		"same · " + parent + " · identical to the current version",
		"older · " + parent + " · identical to an older version",
		"diverged · " + parent + " · diverged from the library",
		"taken · " + parent + " · name already taken",
		"broken · " + parent + " · unreadable",
		"linked · " + parent + " · unreadable",
		"shipped · " + parent + " · absent from the library (delivered by a plugin)",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("listing = %q, want the line %q", text, want)
		}
	}
	if got := snapshot(t, b.root); !maps.Equal(got, before) {
		t.Fatal("the listing wrote into the library")
	}
}

func TestImportRefusesASymlinkedSkillFolder(t *testing.T) {
	b := newBench(t)
	target := t.TempDir()
	writeFile(t, filepath.Join(target, skilllibrary.MarkdownFile), markdown("linked-skill", "A"), 0o600)
	parent := t.TempDir()
	if err := os.Symlink(target, filepath.Join(parent, "linked-skill")); err != nil {
		t.Fatal(err)
	}
	tree := snapshot(t, b.root)

	text := b.mustRun(t, local, "import", "--from="+parent)
	if !strings.Contains(text, "linked-skill · "+parent+" · unreadable") {
		t.Fatalf("listing = %q, want the symlinked folder shown unreadable", text)
	}
	_, err := b.run(t, local, "import", "linked-skill", "--from="+parent)
	if err == nil || !errors.Is(err, skilllibrary.ErrSymlink) && !strings.Contains(err.Error(), skilllibrary.ErrSymlink.Error()) {
		t.Fatalf("import of a symlinked folder: err = %v, want the symlink refusal", err)
	}
	if got := snapshot(t, b.root); !maps.Equal(got, tree) {
		t.Fatal("a refused symlinked folder wrote into the library")
	}
}

func TestImportAsksForFromWhenTwoRootsHoldTheName(t *testing.T) {
	b := newBench(t)
	first, second := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(first, "dup", skilllibrary.MarkdownFile), markdown("dup", "A"), 0o600)
	writeFile(t, filepath.Join(second, "dup", skilllibrary.MarkdownFile), markdown("dup", "B"), 0o600)
	b.settings.Roots = []string{first, second}
	tree := snapshot(t, b.root)

	if _, err := b.run(t, local, "import", "dup"); err == nil || !strings.Contains(err.Error(), "several folders are called dup") {
		t.Fatalf("import with two folders named dup: err = %v, want the ambiguity", err)
	}
	if got := snapshot(t, b.root); !maps.Equal(got, tree) {
		t.Fatal("an ambiguous import wrote into the library")
	}
	b.mustRun(t, local, "import", "dup", "--from="+second)
	if _, err := b.library.Get("dup"); err != nil {
		t.Fatalf("import from the chosen folder: %v", err)
	}
}

func TestImportRefusesAFromFolderThatIsMissingOrNotAFolder(t *testing.T) {
	b := newBench(t)
	missing := filepath.Join(t.TempDir(), "absent")
	file := filepath.Join(t.TempDir(), "plain")
	writeFile(t, file, "not a folder", 0o600)

	for _, from := range []string{missing, file} {
		if _, err := b.run(t, local, "import", "--from="+from); err == nil || !strings.Contains(err.Error(), from) {
			t.Fatalf("listing with --from=%s: err = %v, want a refusal naming the folder", from, err)
		}
		if _, err := b.run(t, local, "import", "deploy", "--from="+from); err == nil || !strings.Contains(err.Error(), from) {
			t.Fatalf("import with --from=%s: err = %v, want a refusal naming the folder", from, err)
		}
	}
}

func TestImportListingShowsAnUnreadableInstalledRootAndNothingForAMissingOne(t *testing.T) {
	b := newBench(t)
	installed := skills.InstalledRoots()
	if len(installed) == 0 {
		t.Fatal("no installed root under the temporary home")
	}
	writeFile(t, installed[0], "a file where the skills folder should be", 0o600)

	text := b.mustRun(t, local, "import")
	if !strings.Contains(text, installed[0]) || !strings.Contains(text, "unreadable") {
		t.Fatalf("listing = %q, want the unreadable installed root named", text)
	}
}

func TestImportListingEscapesTheNamesFoundOnDisk(t *testing.T) {
	b := newBench(t)
	from, folder := t.TempDir(), "demo\x1b[2J"
	if err := os.Symlink(t.TempDir(), filepath.Join(from, folder)); err != nil {
		t.Fatal(err)
	}

	text := b.mustRun(t, local, "import", "--from="+from)
	if strings.Contains(text, "\x1b") || !strings.Contains(text, "demo") {
		t.Fatalf("listing = %q, want the folder named without its control characters", text)
	}
}
