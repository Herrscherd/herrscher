package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

const lookFile = ".fake/mcp.json"

func placeLookFile(t *testing.T, wt string, content []byte, footprinted bool) {
	t.Helper()
	path := filepath.Join(wt, lookFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if !footprinted {
		return
	}
	if err := withHome(wt, func(home homeFS) error {
		recorded := newFootprints()
		recorded.Validated[lookFile] = footprintOf(content)
		return writeFootprints(home, recorded)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestLookAtFileIsCurrentWhenTheFileIsWhatTheSessionWouldWrite(t *testing.T) {
	wt := t.TempDir()
	placeLookFile(t, wt, []byte(`{"a":1}`), true)
	look := LookAtFile(t.Context(), wt, lookFile, ExpectedFile{Content: []byte(`{"a":1}`)}, nil)
	if look.State != FileCurrent || look.Tracked || look.Rel != lookFile {
		t.Fatalf("look = %+v, want current and untracked", look)
	}
}

func TestLookAtFileIsCurrentWhenNeitherTheFileNorTheSessionHasIt(t *testing.T) {
	look := LookAtFile(t.Context(), t.TempDir(), lookFile, ExpectedFile{}, nil)
	if look.State != FileCurrent {
		t.Fatalf("look = %+v, want current", look)
	}
}

func TestLookAtFileIsStaleWhenTheFileDiffersFromWhatTheSessionWouldWrite(t *testing.T) {
	wt := t.TempDir()
	placeLookFile(t, wt, []byte(`{"a":1}`), true)
	look := LookAtFile(t.Context(), wt, lookFile, ExpectedFile{Content: []byte(`{"a":2}`)}, nil)
	if look.State != FileStale {
		t.Fatalf("look = %+v, want stale", look)
	}
}

func TestLookAtFileIsStaleWhenTheFileExistsButTheSessionWouldWriteNone(t *testing.T) {
	wt := t.TempDir()
	placeLookFile(t, wt, []byte(`{"a":1}`), true)
	if look := LookAtFile(t.Context(), wt, lookFile, ExpectedFile{}, nil); look.State != FileStale {
		t.Fatalf("look = %+v, want stale", look)
	}
}

func TestLookAtFileFailsWhenTheFileWasEditedByHand(t *testing.T) {
	wt := t.TempDir()
	placeLookFile(t, wt, []byte(`{"a":1}`), true)
	if err := os.WriteFile(filepath.Join(wt, lookFile), []byte(`{"a":9}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if look := LookAtFile(t.Context(), wt, lookFile, ExpectedFile{Content: []byte(`{"a":9}`)}, nil); look.State != FileFailed {
		t.Fatalf("look = %+v, want failed", look)
	}
}

func TestLookAtFileFailsWhenTheFileHasNoFootprint(t *testing.T) {
	wt := t.TempDir()
	placeLookFile(t, wt, []byte(`{"a":1}`), false)
	if look := LookAtFile(t.Context(), wt, lookFile, ExpectedFile{Content: []byte(`{"a":1}`)}, nil); look.State != FileFailed {
		t.Fatalf("look = %+v, want failed", look)
	}
}

func TestLookAtFileFailsWhenTheFootprintsCannotBeRead(t *testing.T) {
	wt := t.TempDir()
	placeLookFile(t, wt, []byte(`{"a":1}`), false)
	if err := os.MkdirAll(filepath.Join(wt, herrscherDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, footprintFile), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if look := LookAtFile(t.Context(), wt, lookFile, ExpectedFile{Content: []byte(`{"a":1}`)}, nil); look.State != FileFailed {
		t.Fatalf("look = %+v, want failed", look)
	}
}

func TestLookAtFileFailsWhenTheWorktreeCannotBeOpened(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone")
	if look := LookAtFile(t.Context(), missing, lookFile, ExpectedFile{}, nil); look.State != FileFailed {
		t.Fatalf("look = %+v, want failed", look)
	}
}

func TestLookAtFileReportsTrackedWithoutAQuestion(t *testing.T) {
	wt := t.TempDir()
	trackProviderFile(t, wt, lookFile, []byte(`{"a":1}`))
	if err := withHome(wt, func(home homeFS) error {
		recorded := newFootprints()
		recorded.Validated[lookFile] = footprintOf([]byte(`{"a":1}`))
		return writeFootprints(home, recorded)
	}); err != nil {
		t.Fatal(err)
	}
	look := LookAtFile(t.Context(), wt, lookFile, ExpectedFile{Content: []byte(`{"a":1}`)}, &TrackedQuestions{})
	if !look.Tracked || look.State != FileCurrent {
		t.Fatalf("look = %+v, want tracked and current", look)
	}
}

func TestLookAtFileReportsConsentWhileAQuestionOnTheTrackedFileIsOpen(t *testing.T) {
	wt := t.TempDir()
	trackProviderFile(t, wt, lookFile, []byte(`{"a":1}`))
	questions := &TrackedQuestions{}
	asked := make(chan struct{}, 1)
	release := make(chan struct{})
	gate := TrackedGate{Consent: func(context.Context, string, bool) bool {
		asked <- struct{}{}
		<-release
		return true
	}, Questions: questions}
	done := make(chan error, 1)
	go func() {
		_, err := askTrackedConsent(t.Context(), wt, gate, trackedFile{name: lookFile, rel: lookFile}, footprintOf([]byte(`{"a":2}`)))
		done <- err
	}()
	<-asked
	look := LookAtFile(t.Context(), wt, lookFile, ExpectedFile{Content: []byte(`{"a":2}`)}, questions)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if look.State != FileConsent || !look.Tracked {
		t.Fatalf("look = %+v, want tracked with consent pending", look)
	}
}

func TestLookAtFileLeavesATrackedFileNeverWrittenHereToTheRepository(t *testing.T) {
	wt := t.TempDir()
	trackProviderFile(t, wt, lookFile, []byte(`{"a":1}`))
	look := LookAtFile(t.Context(), wt, lookFile, ExpectedFile{Content: []byte(`{"a":2}`)}, &TrackedQuestions{})
	if !look.Tracked || look.State != FileCurrent {
		t.Fatalf("look = %+v, want tracked and current", look)
	}
}

func TestLookAtFileAcceptsTheAbsenceOfAnOptionalFileOnly(t *testing.T) {
	wanted := []byte(`{"a":1}`)
	if look := LookAtFile(t.Context(), t.TempDir(), lookFile, ExpectedFile{Content: wanted, Optional: true}, nil); look.State != FileCurrent {
		t.Fatalf("look = %+v, want current without an optional file", look)
	}
	if look := LookAtFile(t.Context(), t.TempDir(), lookFile, ExpectedFile{Content: wanted}, nil); look.State != FileStale {
		t.Fatalf("look = %+v, want stale without a required file", look)
	}
}

func TestTrackedQuestionsPendingIsFalseWithoutAQuestionSet(t *testing.T) {
	var questions *TrackedQuestions
	if questions.Pending(t.TempDir(), lookFile) {
		t.Fatal("a nil question set reports a pending question")
	}
}

func TestLookAtFileWritesNothingIntoTheWorktree(t *testing.T) {
	wt := t.TempDir()
	placeLookFile(t, wt, []byte(`{"a":1}`), false)
	LookAtFile(t.Context(), wt, lookFile, ExpectedFile{Content: []byte(`{"a":2}`)}, nil)
	if _, err := os.Stat(filepath.Join(wt, herrscherDir)); !os.IsNotExist(err) {
		t.Fatalf("stat %s = %v, want no directory written", herrscherDir, err)
	}
}
