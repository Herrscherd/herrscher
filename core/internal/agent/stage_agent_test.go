package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestStageAgentKeepsPlantedProviderFilesIntactInStagingDirectory(t *testing.T) {
	a := profiledAgent(t, "")
	dst := t.TempDir()
	planted := make(map[string][]byte)
	for _, rel := range providerRels() {
		content := []byte("planted " + rel + "\n")
		path := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		planted[rel] = content
	}
	if err := RecordProviderFiles(dst); err != nil {
		t.Fatal(err)
	}
	files, err := a.StageAgent(dst, t.TempDir(), "/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	for rel, content := range planted {
		onDisk, readErr := os.ReadFile(filepath.Join(dst, rel))
		if readErr != nil {
			t.Fatalf("StageAgent left no %s in the staging directory: %v", rel, readErr)
		}
		if !bytes.Equal(onDisk, content) {
			t.Fatalf("StageAgent changed %s in the staging directory, even for a moment: the server environment must never be written there", rel)
		}
		if _, inMemory := files[rel]; !inMemory {
			t.Fatalf("StageAgent returned no in-memory content for %s", rel)
		}
	}
}
