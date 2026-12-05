package agent

import (
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
)

func TestStageAgentWritesNoProviderFileIntoTheStagingDirectory(t *testing.T) {
	a := profiledAgent(t, "")
	dst := t.TempDir()
	files, err := a.StageAgent(dst, t.TempDir(), "/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	var onDisk []string
	walkErr := filepath.WalkDir(dst, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			rel, relErr := filepath.Rel(dst, path)
			if relErr != nil {
				return relErr
			}
			onDisk = append(onDisk, filepath.ToSlash(rel))
		}
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
	for _, rel := range providerRels() {
		if slices.Contains(onDisk, rel) {
			t.Fatalf("StageAgent wrote %s into the staging directory: the server environment would reach this machine's disk", rel)
		}
		if _, inMemory := files[rel]; !inMemory {
			t.Fatalf("StageAgent returned no in-memory content for %s", rel)
		}
	}
}
