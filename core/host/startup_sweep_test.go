package host

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/stagingtest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestLoadHubStateSweepsTheStagingFilesOfTheState(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	stale := filepath.Join(dir, ".state.json.4242580")
	fresh := filepath.Join(dir, ".state.json.4242581")
	stagingtest.Plant(t, stale, time.Hour)
	stagingtest.Plant(t, fresh, time.Second)
	kept := transcripts.Dir(dir)
	if err := os.MkdirAll(kept, 0o700); err != nil {
		t.Fatal(err)
	}
	ghostStale := filepath.Join(kept, ".ghost.jsonl.4242582")
	ghostFresh := filepath.Join(kept, ".ghost.jsonl.4242583")
	stagingtest.Plant(t, ghostStale, time.Hour)
	stagingtest.Plant(t, ghostFresh, time.Second)

	if _, err := loadHubState(Options{StatePath: statePath}, discardLogger()); err != nil {
		t.Fatalf("loadHubState: %v", err)
	}

	stagingtest.Absent(t, stale)
	stagingtest.Present(t, fresh)
	stagingtest.Absent(t, ghostStale)
	stagingtest.Present(t, ghostFresh)
}

func TestSweepTranscriptStagingCoversSessionsAbsentFromState(t *testing.T) {
	partDir := t.TempDir()
	kept := transcripts.Dir(partDir)
	if err := os.MkdirAll(kept, 0o700); err != nil {
		t.Fatal(err)
	}
	ghostStale := filepath.Join(kept, ".ghost.jsonl.4242590")
	ghostFresh := filepath.Join(kept, ".ghost.jsonl.4242591")
	stagingtest.Plant(t, ghostStale, time.Hour)
	stagingtest.Plant(t, ghostFresh, time.Second)

	sweepTranscriptStaging(partDir)

	stagingtest.Absent(t, ghostStale)
	stagingtest.Present(t, ghostFresh)
}
