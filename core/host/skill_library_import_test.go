package host

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

func skillImportHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
}

func skillImportWrite(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func skillImportSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		out[rel], err = skillImportEntry(path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func skillImportEntry(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	var payload []byte
	if info.Mode().IsRegular() {
		if payload, err = os.ReadFile(path); err != nil {
			return "", err
		}
	}
	var target string
	if info.Mode()&fs.ModeSymlink != 0 {
		if target, err = os.Readlink(path); err != nil {
			return "", err
		}
	}
	return info.Mode().String() + "|" + string(payload) + "|" + target, nil
}

func TestImportCopiesTheBytesAndExecBitsAndLeavesTheSourceAlone(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	parent := t.TempDir()
	skillImportWrite(t, filepath.Join(parent, "notes", "SKILL.md"), skillTestBody("notes", "write things down"), 0o600)
	skillImportWrite(t, filepath.Join(parent, "notes", "scripts", "run.sh"), "echo hi\n", 0o755)
	skillImportWrite(t, filepath.Join(parent, "notes", "annex.md"), "annex\n", 0o600)
	before := skillImportSnapshot(t, parent)

	text := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "import", "notes", "--from="+parent)
	if !strings.Contains(text, "notes") || !strings.Contains(text, "not modified") {
		t.Fatalf("import = %q, want the name and the untouched source", text)
	}
	if got := skillImportSnapshot(t, parent); !equalSnapshots(got, before) {
		t.Fatalf("source folder changed: %v, was %v", got, before)
	}
	content, err := skillLibraryOf(st).OpenVersion("notes", 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := content.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	for rel, want := range map[string]string{"SKILL.md": skillTestBody("notes", "write things down"), "annex.md": "annex\n", "scripts/run.sh": "echo hi\n"} {
		got, readErr := fs.ReadFile(content.FS(), rel)
		if readErr != nil || string(got) != want {
			t.Fatalf("%s in the library = %q, %v; want %q", rel, got, readErr, want)
		}
	}
	info, err := fs.Stat(content.FS(), "scripts/run.sh")
	if err != nil || info.Mode()&0o100 == 0 {
		t.Fatalf("run.sh lost its exec bit: %v, %v", info, err)
	}
	skill, err := skillLibraryOf(st).Get("notes")
	if err != nil || skill.Source() != skilllibrary.SourceImported {
		t.Fatalf("source = %v, %v; want imported", skill.Source(), err)
	}
}

func equalSnapshots(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func TestImportRefusedByTheChecksWritesNothing(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	parent := t.TempDir()
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillImportWrite(t, filepath.Join(parent, "plain", "SKILL.md"), "no frontmatter here", 0o600)
	before := skillImportSnapshot(t, parent)
	tree := skillTestTree(t, st)

	if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "import", "plain", "--from="+parent); err == nil {
		t.Fatal("import of a refused skill succeeded")
	}
	if got := skillTestTree(t, st); !equalStrings(got, tree) {
		t.Fatalf("library changed: %v, was %v", got, tree)
	}
	if got := skillImportSnapshot(t, parent); !equalSnapshots(got, before) {
		t.Fatal("source folder changed after a refusal")
	}
}

func TestImportRefusesATakenNameAndNeverAddsAVersion(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "create", "notes", "--body="+skillTestBody("notes", "library"))
	parent := t.TempDir()
	skillImportWrite(t, filepath.Join(parent, "notes", "SKILL.md"), skillTestBody("notes", "disk"), 0o600)

	if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "import", "notes", "--from="+parent); err == nil {
		t.Fatal("import over a taken name succeeded")
	}
	skill, err := skillLibraryOf(st).Get("notes")
	if err != nil || len(skill.Versions()) != 1 {
		t.Fatalf("taken name gained versions: %v, %v", skill.Versions(), err)
	}
}

func TestImportRefusesALinkInTheSource(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	parent := t.TempDir()
	skillImportWrite(t, filepath.Join(parent, "linked", "SKILL.md"), skillTestBody("linked", "body"), 0o600)
	if err := os.Symlink("/etc/hostname", filepath.Join(parent, "linked", "leak")); err != nil {
		t.Fatal(err)
	}
	if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "import", "linked", "--from="+parent); err == nil {
		t.Fatal("import of a skill holding a link succeeded")
	}
	if _, err := skillLibraryOf(st).Get("linked"); err == nil {
		t.Fatal("a refused import left a skill behind")
	}
}

func TestImportIsRefusedToANonLocalPerson(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	parent := t.TempDir()
	skillImportWrite(t, filepath.Join(parent, "notes", "SKILL.md"), skillTestBody("notes", "body"), 0o600)
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "import", "notes", "--from="+parent); err == nil {
		t.Fatal("a non-local person imported from a folder")
	}
	if _, err := skillLibraryOf(st).Get("notes"); err == nil {
		t.Fatal("a refused import left a skill behind")
	}
}

func TestImportListingNamesEachStateWithoutWriting(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	local := authz.LocalPrincipal
	skillTestMustRun(t, h, local, "skill", "create", "same", "--body="+skillTestBody("same", "A"))
	skillTestMustRun(t, h, local, "skill", "create", "older", "--body="+skillTestBody("older", "A"))
	skillTestMustRun(t, h, local, "skill", "edit", "older", "--body="+skillTestBody("older", "B"))
	skillTestMustRun(t, h, local, "skill", "create", "diverged", "--body="+skillTestBody("diverged", "B"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "taken", "--body="+skillTestBody("taken", "A"))

	parent := t.TempDir()
	skillImportWrite(t, filepath.Join(parent, "fresh", "SKILL.md"), skillTestBody("fresh", "C"), 0o600)
	skillImportWrite(t, filepath.Join(parent, "same", "SKILL.md"), skillTestBody("same", "A"), 0o600)
	skillImportWrite(t, filepath.Join(parent, "older", "SKILL.md"), skillTestBody("older", "A"), 0o600)
	skillImportWrite(t, filepath.Join(parent, "diverged", "SKILL.md"), skillTestBody("diverged", "C"), 0o600)
	skillImportWrite(t, filepath.Join(parent, "taken", "SKILL.md"), skillTestBody("taken", "A"), 0o600)
	skillImportWrite(t, filepath.Join(parent, "broken", "SKILL.md"), "no frontmatter", 0o600)
	skillImportWrite(t, filepath.Join(parent, "shipped", "SKILL.md"), skillTestBody("shipped", "D"), 0o600)
	skillImportWrite(t, filepath.Join(parent, ".herrscher-shipped.json"), `{"shipped":{"digest":"d"}}`, 0o600)
	if err := os.Symlink("/etc/hostname", filepath.Join(parent, "linked")); err != nil {
		t.Fatal(err)
	}
	before := skillTestTree(t, st)

	text := skillTestMustRun(t, h, local, "skill", "import", "--from="+parent)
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
	if got := skillTestTree(t, st); !equalStrings(got, before) {
		t.Fatal("the listing wrote into the library")
	}
}

func TestImportRefusesASymlinkedSkillFolder(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	target := t.TempDir()
	skillImportWrite(t, filepath.Join(target, "SKILL.md"), skillTestBody("linked-skill", "A"), 0o600)
	parent := t.TempDir()
	if err := os.Symlink(target, filepath.Join(parent, "linked-skill")); err != nil {
		t.Fatal(err)
	}
	tree := skillTestTree(t, st)

	text := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "import", "--from="+parent)
	if !strings.Contains(text, "linked-skill · "+parent+" · unreadable") {
		t.Fatalf("listing = %q, want the symlinked folder shown unreadable", text)
	}
	_, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "import", "linked-skill", "--from="+parent)
	if err == nil || !errors.Is(err, skilllibrary.ErrSymlink) && !strings.Contains(err.Error(), skilllibrary.ErrSymlink.Error()) {
		t.Fatalf("import of a symlinked folder: err = %v, want the symlink refusal", err)
	}
	if got := skillTestTree(t, st); !equalStrings(got, tree) {
		t.Fatal("a refused symlinked folder wrote into the library")
	}
}

func TestImportAsksForFromWhenTwoRootsHoldTheName(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	first, second := t.TempDir(), t.TempDir()
	skillImportWrite(t, filepath.Join(first, "dup", "SKILL.md"), skillTestBody("dup", "A"), 0o600)
	skillImportWrite(t, filepath.Join(second, "dup", "SKILL.md"), skillTestBody("dup", "B"), 0o600)
	cfg, err := json.Marshal(config.Config{Skills: &config.SkillsConfig{Roots: []string{first, second}}})
	if err != nil {
		t.Fatal(err)
	}
	skillImportWrite(t, config.DefaultPath(), string(cfg), 0o600)
	tree := skillTestTree(t, st)

	if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "import", "dup"); err == nil || !strings.Contains(err.Error(), "several folders are called dup") {
		t.Fatalf("import with two folders named dup: err = %v, want the ambiguity", err)
	}
	if got := skillTestTree(t, st); !equalStrings(got, tree) {
		t.Fatal("an ambiguous import wrote into the library")
	}
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "import", "dup", "--from="+second)
	if _, err := skillLibraryOf(st).Get("dup"); err != nil {
		t.Fatalf("import from the chosen folder: %v", err)
	}
}

func TestImportRefusesAFromFolderThatIsMissingOrNotAFolder(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	missing := filepath.Join(t.TempDir(), "absent")
	file := filepath.Join(t.TempDir(), "plain")
	skillImportWrite(t, file, "not a folder", 0o600)

	for _, from := range []string{missing, file} {
		if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "import", "--from="+from); err == nil || !strings.Contains(err.Error(), from) {
			t.Fatalf("listing with --from=%s: err = %v, want a refusal naming the folder", from, err)
		}
		if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "import", "deploy", "--from="+from); err == nil || !strings.Contains(err.Error(), from) {
			t.Fatalf("import with --from=%s: err = %v, want a refusal naming the folder", from, err)
		}
	}
}

func TestImportListingShowsAnUnreadableInstalledRootAndNothingForAMissingOne(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	installed := skills.InstalledRoots()
	if len(installed) == 0 {
		t.Fatal("no installed root under the temporary home")
	}
	skillImportWrite(t, installed[0], "a file where the skills folder should be", 0o600)

	text := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "import")
	if !strings.Contains(text, installed[0]) || !strings.Contains(text, "unreadable") {
		t.Fatalf("listing = %q, want the unreadable installed root named", text)
	}
}

func TestImportListingEscapesTheNamesFoundOnDisk(t *testing.T) {
	skillImportHome(t)
	h := skillTestHub(t, skillTestStore(t))
	from, folder := t.TempDir(), "demo\x1b[2J"
	if err := os.Symlink(t.TempDir(), filepath.Join(from, folder)); err != nil {
		t.Fatal(err)
	}

	text := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "import", "--from="+from)
	if strings.Contains(text, "\x1b") || !strings.Contains(text, "demo") {
		t.Fatalf("listing = %q, want the folder named without its control characters", text)
	}
}
