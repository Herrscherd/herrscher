package skilllibrary

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func snapshotTree(t *testing.T, base string) map[string]string {
	t.Helper()
	tree := make(map[string]string)
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			tree[path] = "dir"
			return nil
		}
		data, readErr := os.ReadFile(path)
		tree[path] = string(data)
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func TestInspectingAProjectionReportsAHandEditedCopyAndChangesNothing(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	edited := copyPath(base, "alpha", testSkillsDir(), "web")
	if err := os.WriteFile(edited, []byte("hand edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := snapshotTree(t, base)

	edits, err := InspectProjection(base, "alpha", projectionDirs(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []ProjectionEdit{{Name: "web", Path: filepath.Join(base, "alpha", testSkillsDir(), "web")}}
	if !slices.Equal(edits, want) {
		t.Fatalf("edits = %v, want %v", edits, want)
	}
	if after := snapshotTree(t, base); !maps.Equal(before, after) {
		t.Fatalf("inspection changed the projection: before %v, after %v", before, after)
	}
}

func TestInspectingAProjectionListsTheCopyKeptAsideForTheSession(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	if err := os.WriteFile(copyPath(base, "alpha", testSkillsDir(), "web"), []byte("hand edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	projectSession(t, lib, base, "alpha")

	edits, err := InspectProjection(base, "alpha", projectionDirs(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []ProjectionEdit{{Name: "web-1", Path: filepath.Join(base, ".kept", "alpha", "web-1"), Kept: true}}
	if !slices.Equal(edits, want) {
		t.Fatalf("edits = %v, want %v", edits, want)
	}
}

func TestInspectingASessionWithoutProjectionReadsNothingAndCreatesNothing(t *testing.T) {
	base := projectionBase(t)
	edits, err := InspectProjection(base, "ghost", projectionDirs(), nil)
	if err != nil || edits != nil {
		t.Fatalf("edits = %v, err = %v, want none", edits, err)
	}
	if _, err := os.Stat(base); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("inspection created %s, stat err = %v", base, err)
	}
}

func TestInspectingAnotherSessionOfAProjectionFindsNoEditsForIt(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	edits, err := InspectProjection(base, "ghost", projectionDirs(), nil)
	if err != nil || edits != nil {
		t.Fatalf("edits = %v, err = %v, want none for a session without projection", edits, err)
	}
}

func TestInspectingAProjectionReadsAgainWhenTheRecordMovesBetweenReads(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	if err := os.WriteFile(copyPath(base, "alpha", testSkillsDir(), "web"), []byte("hand edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	reads := 0
	edits, err := inspectProjection(base, "alpha", func(root *os.Root) {
		reads++
		if reads > 1 {
			return
		}
		record, err := readProjectionRecord(root, "alpha")
		if err != nil {
			t.Fatal(err)
		}
		record.Copies = make(manifest)
		if err := writeProjectionRecord(root, "alpha", record); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if reads != 2 {
		t.Fatalf("the projection was read %d times, want 2: the record moved once", reads)
	}
	if len(edits) != 0 {
		t.Fatalf("edits = %v, want none: the record no longer holds the copy", edits)
	}
}

func TestInspectingAProjectionLeavesOutACopyWhoseEntryKeepsMoving(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	if err := os.WriteFile(copyPath(base, "alpha", testSkillsDir(), "web"), []byte("hand edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	version := 0
	edits, err := inspectProjection(base, "alpha", func(root *os.Root) {
		record, err := readProjectionRecord(root, "alpha")
		if err != nil {
			t.Fatal(err)
		}
		version++
		for key, copied := range record.Copies {
			copied.Version = 100 + version
			record.Copies[key] = copied
		}
		if err := writeProjectionRecord(root, "alpha", record); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if version != projectionReadAttempts {
		t.Fatalf("the record was rewritten %d times, want %d attempts", version, projectionReadAttempts)
	}
	if len(edits) != 0 {
		t.Fatalf("edits = %v, want none: the entry moved at every attempt", edits)
	}
}
