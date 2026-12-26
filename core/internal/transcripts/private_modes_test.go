package transcripts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheTranscriptAndItsDirectoryAreOwnerOnly(t *testing.T) {
	transcript := Path(filepath.Join(t.TempDir(), "sessions"), "s1")
	if err := Append(quietLog(), transcript, Entry{Ts: "t", Role: "user", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	assertMode(t, transcript, 0o600)
	assertMode(t, filepath.Dir(transcript), 0o750)
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s mode = %o, want %o", path, got, want)
	}
}
