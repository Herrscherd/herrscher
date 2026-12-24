package skilllibrary

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Herrscherd/herrscher/core/skills"
)

type rereadFS struct {
	first fstest.MapFS
	later fstest.MapFS
	reads int
}

func (r *rereadFS) Open(name string) (fs.File, error) {
	if name == skillMarkdown {
		r.reads++
		if r.reads > 1 {
			return r.later.Open(name)
		}
	}
	return r.first.Open(name)
}

func TestStoredBytesMatchTheirDigestWhenTheSourceChanges(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	src := &rereadFS{first: body("first"), later: body("second")}
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), mustAuthor(t), src, "", nil); err != nil {
		t.Fatal(err)
	}
	skill, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := lib.OpenVersion("demo", 1)
	if err != nil {
		t.Fatal(err)
	}
	closeWhenDone(t, stored)
	digest, err := skills.TreeDigest(stored.FS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	if digest != skill.Current().Digest {
		t.Fatalf("stored bytes digest %s; record holds %s", digest, skill.Current().Digest)
	}
}

type lyingSizeFS struct {
	base fstest.MapFS
}

type lyingEntry struct {
	fs.DirEntry
}

type lyingInfo struct {
	fs.FileInfo
}

func (lyingInfo) Size() int64 {
	return 1
}

func (e lyingEntry) Info() (fs.FileInfo, error) {
	info, err := e.DirEntry.Info()
	return lyingInfo{FileInfo: info}, err
}

func (l lyingSizeFS) Open(name string) (fs.File, error) {
	return l.base.Open(name)
}

func (l lyingSizeFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := l.base.ReadDir(name)
	for i, entry := range entries {
		entries[i] = lyingEntry{DirEntry: entry}
	}
	return entries, err
}

func TestSizeIsCountedNotTrusted(t *testing.T) {
	lib, dir := openTemp(t)
	big := fstest.MapFS{"SKILL.md": {Data: make([]byte, skills.MaxSkillFileBytes+1)}}
	_, _, err := lib.Create(context.Background(), personSpec(t, "demo"), mustAuthor(t), lyingSizeFS{base: big}, "", nil)
	if _, ok := errors.AsType[*LimitError](err); !ok {
		t.Fatalf("Create with a lying size = %v; want LimitError", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("refused content left a directory: %v", err)
	}
}

func TestRefusedVersionLeavesNoStagingDirectory(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	noSkill := fstest.MapFS{"notes.md": {Data: []byte("no skill file")}}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, noSkill, "", nil); !errors.Is(err, ErrNoSkillFile) {
		t.Fatalf("AddVersion without SKILL.md = %v; want ErrNoSkillFile", err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "demo", versionsDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), scratchPrefix) {
			t.Fatalf("refused version left scratch %s", entry.Name())
		}
	}
}

func TestAbandonedScratchOfAnOlderWriteIsSwept(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, "demo", versionsDir, scratchPrefix+"abandoned")
	if err := os.Mkdir(stale, dirMode); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v2"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("abandoned scratch survived the next write: %v", err)
	}
}

func TestListReturnsReadableSkillsAroundACorruptOne(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	for _, name := range []string{"alpha", "bravo", "charlie"} {
		if _, _, err := lib.Create(ctx, personSpec(t, name), by, bodyNamed(name, "v1"), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "bravo", recordFile), []byte("{"), fileMode); err != nil {
		t.Fatal(err)
	}
	found, err := lib.List()
	if len(found) != 2 || found[0].Name() != "alpha" || found[1].Name() != "charlie" {
		t.Fatalf("List = %v; want alpha and charlie", found)
	}
	corrupt, ok := errors.AsType[*CorruptError](err)
	if !ok || corrupt.Skill != "bravo" {
		t.Fatalf("List error = %v; want a CorruptError for bravo", err)
	}
}

func TestRevertRefusesATamperedVersion(t *testing.T) {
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
	if err := os.WriteFile(tampered, []byte("---\nname: demo\ndescription: a test skill\n---\ntampered"), fileMode); err != nil {
		t.Fatal(err)
	}
	_, _, err := lib.Revert(ctx, "demo", 1, 2, by, "", nil)
	corrupt, ok := errors.AsType[*CorruptError](err)
	if !ok || !errors.Is(err, ErrDigestMismatch) || corrupt.Skill != "demo" {
		t.Fatalf("Revert of a tampered version = %v; want a CorruptError with ErrDigestMismatch", err)
	}
	if recordBytes(t, dir) != before {
		t.Fatal("a refused revert changed the record")
	}
}

func TestExecutableBitSelectsTheStoredMode(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	runnable := fstest.MapFS{
		"SKILL.md": {Data: []byte("---\nname: demo\ndescription: a test skill\n---\nskill"), Mode: 0o644},
		"run.sh":   {Data: []byte("echo hi"), Mode: 0o755},
	}
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, runnable, "", nil); err != nil {
		t.Fatal(err)
	}
	want := map[string]os.FileMode{
		filepath.Join(dir, "demo", versionsDir, "1", "run.sh"):      0o700,
		filepath.Join(dir, "demo", versionsDir, "1", skillMarkdown): 0o600,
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
	onlyModeChanged := fstest.MapFS{
		"SKILL.md": {Data: []byte("---\nname: demo\ndescription: a test skill\n---\nskill"), Mode: 0o644},
		"run.sh":   {Data: []byte("echo hi"), Mode: 0o644},
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, onlyModeChanged, "", nil); !errors.Is(err, ErrSameContent) {
		t.Fatalf("AddVersion with only the exec bit changed = %v; want ErrSameContent", err)
	}
}

type blockingFS struct {
	base    fstest.MapFS
	entered chan struct{}
	release chan struct{}
}

func (b blockingFS) Open(name string) (fs.File, error) {
	if name == skillMarkdown {
		b.entered <- struct{}{}
		<-b.release
	}
	return b.base.Open(name)
}

func TestSecondWriterWaitsForTheLockAndWritesNothing(t *testing.T) {
	lib, dir := openTemp(t)
	by := mustAuthor(t)
	slow := blockingFS{base: bodyNamed("slow", "slow"), entered: make(chan struct{}, 1), release: make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		_, _, err := lib.Create(context.Background(), personSpec(t, "slow"), by, slow, "", nil)
		done <- err
	}()
	<-slow.entered

	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, _, err := lib.Create(short, personSpec(t, "second"), by, bodyNamed("second", "second"), "", nil); err == nil {
		t.Fatal("a second writer got through while the first held the lock")
	}
	if _, err := os.Stat(filepath.Join(dir, "second")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the refused writer left a directory: %v", err)
	}

	close(slow.release)
	if err := <-done; err != nil {
		t.Fatalf("the first writer failed: %v", err)
	}
}

func TestSymlinkedSkillDirectoryIsRefused(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "real"), by, bodyNamed("real", "v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "real"), filepath.Join(dir, "linked")); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
	_, _, err := lib.Create(ctx, personSpec(t, "linked"), by, bodyNamed("linked", "v2"), "", nil)
	corrupt, ok := errors.AsType[*CorruptError](err)
	if !ok || !errors.Is(err, ErrSymlink) {
		t.Fatalf("Create on a symlinked skill = %v; want a CorruptError with ErrSymlink", err)
	}
	if corrupt.Skill != "linked" {
		t.Fatalf("CorruptError names %q; want linked", corrupt.Skill)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "real", versionsDir))
	if err != nil || len(entries) != 1 {
		t.Fatalf("the target of the symlink changed: %v, %v", entries, err)
	}
}

func TestMissingStoredVersionIsTyped(t *testing.T) {
	lib, dir := openTemp(t)
	ctx := context.Background()
	by := mustAuthor(t)
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), by, body("v1"), "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.AddVersion(ctx, "demo", 1, by, body("v2"), "", nil); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "demo", versionsDir, "1")); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.OpenVersion("demo", 1); !errors.Is(err, ErrMissingVersion) {
		t.Fatalf("OpenVersion of a missing version = %v; want ErrMissingVersion", err)
	}
	if _, _, err := lib.Revert(ctx, "demo", 1, 2, by, "", nil); !errors.Is(err, ErrMissingVersion) {
		t.Fatalf("Revert from a missing version = %v; want ErrMissingVersion", err)
	}
}
