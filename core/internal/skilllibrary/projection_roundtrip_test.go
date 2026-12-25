package skilllibrary

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func treeBytes(t *testing.T, fsys fs.FS) map[string][]byte {
	t.Helper()
	files := make(map[string][]byte)
	err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		data, readErr := fs.ReadFile(fsys, name)
		files[name] = data
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func projectedTree(t *testing.T, base, session string) map[string][]byte {
	t.Helper()
	return treeBytes(t, os.DirFS(filepath.Join(base, session, testSkillsDir(), "web")))
}

func libraryTree(t *testing.T, lib *Library, number int) map[string][]byte {
	t.Helper()
	content, err := lib.OpenVersion("web", number)
	if err != nil {
		t.Fatal(err)
	}
	defer closeContent(t, content)
	return treeBytes(t, content.FS())
}

func closeContent(t *testing.T, content interface{ Close() error }) {
	t.Helper()
	if err := content.Close(); err != nil {
		t.Fatal(err)
	}
}

func assertSameTree(t *testing.T, want, got map[string][]byte) {
	t.Helper()
	if !slices.Equal(slices.Sorted(maps.Keys(want)), slices.Sorted(maps.Keys(got))) {
		t.Fatalf("files = %v, want %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
	for name, data := range want {
		if !bytes.Equal(got[name], data) {
			t.Fatalf("%s = %q, want %q", name, got[name], data)
		}
	}
}

func TestProjectionRoundTripIsByteForByteIdenticalToTheLibraryVersion(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	assertSameTree(t, libraryTree(t, lib, 1), projectedTree(t, base, "alpha"))
	addWebV2(t, lib)
	projectSession(t, lib, base, "alpha", "web")
	assertSameTree(t, libraryTree(t, lib, 2), projectedTree(t, base, "alpha"))
}
