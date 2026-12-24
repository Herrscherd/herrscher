package skilllibrary

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/skills"
)

func testClock() time.Time {
	return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
}

func openTemp(t *testing.T) (*Library, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "skill-library")
	return Open(dir, testClock), dir
}

func mustAuthor(t *testing.T) Author {
	t.Helper()
	by, err := NewAuthor("local")
	if err != nil {
		t.Fatal(err)
	}
	return by
}

func mustOwner(t *testing.T, kind OwnerKind, id string) Owner {
	t.Helper()
	owner, err := NewOwner(kind, id)
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

func personSpec(t *testing.T, name string) Spec {
	t.Helper()
	return Spec{Name: name, Owner: mustOwner(t, OwnerPerson, "local"), Source: SourceCreated}
}

func body(text string) fstest.MapFS {
	return bodyNamed("demo", text)
}

func bodyNamed(name, text string) fstest.MapFS {
	return fstest.MapFS{
		"SKILL.md":        {Data: []byte("---\nname: " + name + "\ndescription: a test skill\n---\n" + text)},
		"scripts/run.sh":  {Data: []byte("echo " + text)},
		"references/a.md": {Data: []byte("reference " + text)},
	}
}

func readContent(t *testing.T, lib *Library, number int) map[string]string {
	t.Helper()
	content, err := lib.OpenVersion("demo", number)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := content.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}()
	files := make(map[string]string)
	err = fs.WalkDir(content.FS(), ".", func(rel string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		payload, err := fs.ReadFile(content.FS(), rel)
		files[rel] = string(payload)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func recordBytes(t *testing.T, dir string) string {
	t.Helper()
	payload, err := os.ReadFile(filepath.Join(dir, "demo", recordFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func TestOpenTouchesNoDisk(t *testing.T) {
	lib, dir := openTemp(t)
	listed, err := lib.List()
	if err != nil || len(listed) != 0 {
		t.Fatalf("List on a missing library = %v, %v; want none", listed, err)
	}
	if _, err := lib.Get("demo"); !errors.Is(err, ErrUnknownSkill) {
		t.Fatalf("Get on a missing library = %v; want ErrUnknownSkill", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Open and reads created %s: %v", dir, err)
	}
}

func TestCreateThenReadBack(t *testing.T) {
	lib, _ := openTemp(t)
	by := mustAuthor(t)
	created, _, err := lib.Create(context.Background(), personSpec(t, "demo"), by, body("v1"), "first", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name() != "demo" || got.Owner().Visibility() != projects.VisibilityPrivate || got.Source() != SourceCreated {
		t.Fatalf("Get = %+v; want the created skill", got)
	}
	current := got.Current()
	if current.Number != 1 || current.Author.Person() != "local" || current.Note != "first" || !current.At.Equal(testClock()) {
		t.Fatalf("current version = %+v; want number 1 by local at the clock", current)
	}
	if current != created.Current() {
		t.Fatalf("Create returned %+v and Get holds %+v", created.Current(), current)
	}
	files := readContent(t, lib, 1)
	if files["scripts/run.sh"] != "echo v1" || files["SKILL.md"] != "---\nname: demo\ndescription: a test skill\n---\nv1" {
		t.Fatalf("content of version 1 = %v", files)
	}
}

func TestAddVersionKeepsHistory(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	added, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v2"), "second", nil)
	if err != nil {
		t.Fatal(err)
	}
	if added.Current().Number != 2 {
		t.Fatalf("added version = %d; want 2", added.Current().Number)
	}
	skill, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(skill.Versions()) != 2 || skill.Current().Number != 2 {
		t.Fatalf("versions = %+v", skill.Versions())
	}
	if readContent(t, lib, 1)["scripts/run.sh"] != "echo v1" {
		t.Fatal("version 1 changed after version 2 was added")
	}
	if readContent(t, lib, 2)["scripts/run.sh"] != "echo v2" {
		t.Fatal("version 2 does not hold its content")
	}
}

func TestRevertCreatesNewVersionAndKeepsHistory(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v2"), "", nil); err != nil {
		t.Fatal(err)
	}
	reverted, _, err := lib.Revert(ctx, "demo", 1, 2, by, "back to the first", nil)
	if err != nil {
		t.Fatal(err)
	}
	if reverted.Current().Number != 3 || reverted.Current().Origin != 1 {
		t.Fatalf("reverted skill = %+v; want current number 3 with origin 1", reverted.Current())
	}
	skill, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(skill.Versions()) != 3 || skill.Current().Digest != skill.Versions()[0].Digest {
		t.Fatalf("after revert: versions = %+v", skill.Versions())
	}
	if readContent(t, lib, 3)["scripts/run.sh"] != "echo v1" {
		t.Fatal("version 3 does not hold the content of version 1")
	}
	if readContent(t, lib, 2)["scripts/run.sh"] != "echo v2" {
		t.Fatal("reverting removed version 2")
	}
}

func TestRevertToCurrentContentCreatesNothing(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	before := recordBytes(t, dir)
	if _, _, err := lib.Revert(ctx, "demo", 1, 1, by, "", nil); !errors.Is(err, ErrSameContent) {
		t.Fatalf("Revert to the current content = %v; want ErrSameContent", err)
	}
	if recordBytes(t, dir) != before {
		t.Fatal("a refused revert changed the record")
	}
}

func TestStaleExpectedVersionIsRefusedWithoutWrite(t *testing.T) {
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
	_, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v3"), "", nil)
	moved, ok := errors.AsType[*VersionMovedError](err)
	if !ok || moved.Expected != 1 || moved.Current != 2 {
		t.Fatalf("AddVersion with a stale expected version = %v; want VersionMovedError{1, 2}", err)
	}
	if recordBytes(t, dir) != before {
		t.Fatal("a refused version changed the record")
	}
	if _, err := lib.OpenVersion("demo", 3); !errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("refused version left content behind: %v", err)
	}
}

func TestSameContentCreatesNoVersion(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v1"), "", nil); !errors.Is(err, ErrSameContent) {
		t.Fatalf("AddVersion with unchanged content = %v; want ErrSameContent", err)
	}
	skill, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(skill.Versions()) != 1 {
		t.Fatalf("unchanged content made version %d", skill.Current().Number)
	}
}

func TestConcurrentWritersLoseNothing(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	const writers = 8
	var accepted atomic.Int32
	var refused atomic.Int32
	var group sync.WaitGroup
	for i := range writers {
		group.Add(1)
		go func() {
			defer group.Done()
			_, _, err := lib.AddVersion(ctx, "demo", 1, by, body(fmt.Sprintf("writer %d", i)), "", nil)
			switch {
			case err == nil:
				accepted.Add(1)
			case isMoved(err):
				refused.Add(1)
			default:
				t.Errorf("writer %d: %v", i, err)
			}
		}()
	}
	group.Wait()
	if accepted.Load() != 1 || refused.Load() != writers-1 {
		t.Fatalf("accepted %d and refused %d writers; want 1 and %d", accepted.Load(), refused.Load(), writers-1)
	}
	skill, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(skill.Versions()) != 2 {
		t.Fatalf("versions after the race = %d; want 2", len(skill.Versions()))
	}
	if !strings.HasPrefix(readContent(t, lib, 2)["SKILL.md"], "---") {
		t.Fatal("version 2 is not readable")
	}
}

func TestInterruptedWriteIsIgnoredThenReplaced(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(dir, "demo", versionsDir, "2")
	if err := os.MkdirAll(orphan, dirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphan, skillMarkdown), []byte("half written"), fileMode); err != nil {
		t.Fatal(err)
	}
	skill, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(skill.Versions()) != 1 {
		t.Fatalf("an orphan content was read as version %d", skill.Current().Number)
	}
	if _, err := lib.OpenVersion("demo", 2); !errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("OpenVersion of an orphan = %v; want ErrUnknownVersion", err)
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v2"), "", nil); err != nil {
		t.Fatal(err)
	}
	files := readContent(t, lib, 2)
	if files["SKILL.md"] == "half written" || files["scripts/run.sh"] != "echo v2" {
		t.Fatalf("version 2 kept the orphan: %v", files)
	}
}

func TestUnreadableRecordIsReportedAndKept(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	broken := "{not json"
	if err := os.WriteFile(filepath.Join(dir, "demo", recordFile), []byte(broken), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Get("demo"); !isCorrupt(err) {
		t.Fatalf("Get on an unreadable record = %v; want CorruptError", err)
	}
	if _, err := lib.List(); !isCorrupt(err) {
		t.Fatalf("List on an unreadable record = %v; want CorruptError", err)
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v2"), "", nil); !isCorrupt(err) {
		t.Fatalf("AddVersion on an unreadable record = %v; want CorruptError", err)
	}
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v9"), "", nil); !isCorrupt(err) {
		t.Fatalf("Create over an unreadable record = %v; want CorruptError", err)
	}
	if recordBytes(t, dir) != broken {
		t.Fatal("an unreadable record was replaced")
	}
}

func TestRecordTheSystemCannotReadIsReportedAsUnreadable(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	for _, name := range []string{"demo", "other"} {
		if _, _, err := lib.Create(ctx, personSpec(t, name), by, bodyNamed(name, "v1"), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	record := filepath.Join(dir, "demo", recordFile)
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(record, dirMode); err != nil {
		t.Fatal(err)
	}
	_, err := lib.Get("demo")
	corrupt, ok := errors.AsType[*CorruptError](err)
	if !ok || corrupt.Skill != "demo" {
		t.Fatalf("Get on a record the system cannot read = %v; want a CorruptError for demo", err)
	}
	found, err := lib.List()
	if len(found) != 1 || found[0].Name() != "other" || !isCorrupt(err) {
		t.Fatalf("List = %v, %v; want other and a CorruptError", found, err)
	}
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v9"), "", nil); !errors.Is(err, ErrSkillExists) {
		t.Fatalf("Create over a record the system cannot read = %v; want ErrSkillExists", err)
	}
}

func isMoved(err error) bool {
	_, ok := errors.AsType[*VersionMovedError](err)
	return ok
}

func isCorrupt(err error) bool {
	_, ok := errors.AsType[*CorruptError](err)
	return ok
}

func TestSymlinkContentIsRefusedBeforeAnyWrite(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	linked := fstest.MapFS{
		"SKILL.md": {Data: []byte("x")},
		"escape":   {Data: []byte("/etc/passwd"), Mode: fs.ModeSymlink},
	}
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, linked, "", nil); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Create with a symbolic link = %v; want ErrSymlink", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a refused symbolic link left the skill directory: %v", err)
	}
}

func TestNamesStayInsideTheLibrary(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	for _, name := range []string{"", "..", "../escape", "a/b", `a\b`, ".hidden"} {
		if _, _, err := lib.Create(ctx, personSpec(t, name), by, bodyNamed(name, "v1"), "", nil); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("Create(%q) = %v; want ErrInvalidName", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a refused name wrote outside the library: %v", err)
	}
}

func TestBoundsRefuseOversizedContent(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	tooManyFiles := fstest.MapFS{"SKILL.md": {Data: []byte("x")}}
	for i := range skills.MaxSkillFiles {
		tooManyFiles[fmt.Sprintf("f%03d.md", i)] = &fstest.MapFile{Data: []byte("x")}
	}
	oversizedFile := fstest.MapFS{
		"SKILL.md": {Data: make([]byte, skills.MaxSkillFileBytes+1)},
	}
	oversizedTotal := fstest.MapFS{"SKILL.md": {Data: make([]byte, skills.MaxSkillFileBytes)}}
	for i := range 5 {
		oversizedTotal[fmt.Sprintf("part%02d.bin", i)] = &fstest.MapFile{Data: make([]byte, skills.MaxSkillFileBytes)}
	}
	cases := map[string]fstest.MapFS{
		"files": tooManyFiles,
		"file":  oversizedFile,
		"total": oversizedTotal,
	}
	for measure, content := range cases {
		name := "too-big-" + measure
		_, _, err := lib.Create(ctx, personSpec(t, name), by, content, "", nil)
		if _, ok := errors.AsType[*LimitError](err); !ok {
			t.Fatalf("Create with too many %s = %v; want LimitError", measure, err)
		}
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("refused %s left a directory: %v", measure, err)
		}
	}
}

func TestFileModesArePrivate(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	want := map[string]os.FileMode{
		filepath.Join(dir, "demo"):                                  0o700,
		filepath.Join(dir, "demo", versionsDir):                     0o700,
		filepath.Join(dir, "demo", versionsDir, "1"):                0o700,
		filepath.Join(dir, "demo", versionsDir, "1", skillMarkdown): 0o600,
		filepath.Join(dir, "demo", recordFile):                      0o600,
	}
	for path, mode := range want {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != mode {
			t.Fatalf("%s has mode %o; want %o", path, got, mode)
		}
	}
}

func TestPluginSkillIsReadOnly(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "from-plugin"), by, bodyNamed("from-plugin", "v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.AddVersion(ctx, "from-plugin", 1, by, bodyNamed("from-plugin", "v2"), "", nil); err != nil {
		t.Fatal(err)
	}
	setSource(t, dir, "from-plugin", SourcePlugin)
	if _, _, err := lib.Revert(ctx, "from-plugin", 1, 2, by, "", nil); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("Revert on a plugin skill = %v; want ErrReadOnly", err)
	}
	if _, _, err := lib.AddVersion(ctx, "from-plugin", 2, by, bodyNamed("from-plugin", "v3"), "", nil); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("AddVersion on a plugin skill = %v; want ErrReadOnly", err)
	}
	skill, err := lib.Get("from-plugin")
	if err != nil {
		t.Fatal(err)
	}
	if len(skill.Versions()) != 2 {
		t.Fatalf("a plugin skill gained versions: %d", len(skill.Versions()))
	}
}

func closeWhenDone(t *testing.T, c io.Closer) {
	t.Helper()
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
}

func setSource(t *testing.T, dir, name string, source Source) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	closeWhenDone(t, root)
	rec, err := loadRecord(root, name)
	if err != nil {
		t.Fatal(err)
	}
	rec.Source = source
	if err := writeRecord(root, rec); err != nil {
		t.Fatal(err)
	}
}

func TestAuthorIsRequired(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	if _, err := NewAuthor("  "); !errors.Is(err, ErrNoAuthor) {
		t.Fatalf("NewAuthor(blank) = %v; want ErrNoAuthor", err)
	}
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), Author{}, body("v1"), "", nil); !errors.Is(err, ErrNoAuthor) {
		t.Fatalf("Create without an author = %v; want ErrNoAuthor", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a refused author left the skill directory: %v", err)
	}
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, Author{}, body("v2"), "", nil); !errors.Is(err, ErrNoAuthor) {
		t.Fatalf("AddVersion without an author = %v; want ErrNoAuthor", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo", versionsDir, "2")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a refused author left version 2 on disk: %v", err)
	}
}

func TestCreateRefusesAnExistingName(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v2"), "", nil); !errors.Is(err, ErrSkillExists) {
		t.Fatalf("second Create = %v; want ErrSkillExists", err)
	}
}

func TestContentNeedsSkillFile(t *testing.T) {
	lib, _ := openTemp(t)
	by := mustAuthor(t)
	bare := fstest.MapFS{"notes.md": {Data: []byte("x")}}
	if _, _, err := lib.Create(context.Background(), personSpec(t, "demo"), by, bare, "", nil); !errors.Is(err, ErrNoSkillFile) {
		t.Fatalf("Create without SKILL.md = %v; want ErrNoSkillFile", err)
	}
}

func TestOwnerVisibilityFollowsKind(t *testing.T) {
	cases := map[OwnerKind]projects.Visibility{
		OwnerPerson:  projects.VisibilityPrivate,
		OwnerProject: projects.VisibilityProject,
		OwnerOrg:     projects.VisibilityOrg,
	}
	for kind, want := range cases {
		owner := mustOwner(t, kind, "id")
		if got := owner.Visibility(); got != want {
			t.Fatalf("owner kind %d has visibility %q; want %q", kind, got, want)
		}
	}
	if _, err := NewOwner(0, "id"); !errors.Is(err, ErrInvalidOwner) {
		t.Fatalf("NewOwner without a kind = %v; want ErrInvalidOwner", err)
	}
	if _, err := NewOwner(OwnerOrg, " "); !errors.Is(err, ErrInvalidOwner) {
		t.Fatalf("NewOwner without an id = %v; want ErrInvalidOwner", err)
	}
	if _, err := ParseOwnerKind("team"); !errors.Is(err, ErrInvalidOwner) {
		t.Fatalf("ParseOwnerKind(team) = %v; want ErrInvalidOwner", err)
	}
	if _, err := ParseSource("pasted"); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("ParseSource(pasted) = %v; want ErrInvalidSource", err)
	}
}

func TestListReturnsSkillsByName(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	for _, name := range []string{"zeta", "alpha"} {
		if _, _, err := lib.Create(ctx, personSpec(t, name), by, bodyNamed(name, name), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := lib.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].Name() != "alpha" || listed[1].Name() != "zeta" {
		t.Fatalf("List = %v; want alpha then zeta", listed)
	}
}
