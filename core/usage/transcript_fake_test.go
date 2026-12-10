package usage

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	fakeKind        = "testbackend"
	fakeTranscripts = "projects"
)

func fakeAt() time.Time {
	return time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC)
}

type fakeTranscriptFormat struct{}

func (fakeTranscriptFormat) Dir(profileDir string) (string, bool) {
	if profileDir == "" {
		return "", false
	}
	return filepath.Join(profileDir, fakeTranscripts), true
}

func (fakeTranscriptFormat) NewReader(string) contracts.TranscriptReader {
	return &fakeTranscriptReader{}
}

type fakeTranscriptReader struct {
	Lines int64 `json:"lines"`
}

func (r *fakeTranscriptReader) Line(line []byte, emit func(contracts.TokenEvent)) {
	key, value, found := strings.Cut(strings.TrimSpace(string(line)), " ")
	tokens, err := strconv.ParseInt(value, 10, 64)
	if !found || err != nil {
		return
	}
	event := contracts.TokenEvent{At: fakeAt(), Session: "s", Model: "m", In: tokens, Out: r.Lines}
	r.Lines++
	if key != "-" {
		event.DedupeKey = key
	}
	emit(event)
}

func (r *fakeTranscriptReader) State() ([]byte, error) {
	return json.Marshal(r)
}

func (r *fakeTranscriptReader) Restore(state []byte) error {
	var restored fakeTranscriptReader
	if err := json.Unmarshal(state, &restored); err != nil {
		return fmt.Errorf("%w: %w", contracts.ErrTranscriptState, err)
	}
	*r = restored
	return nil
}

func registerFakeBackend(t *testing.T) {
	t.Helper()
	previous := contracts.Default
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest:    contracts.Manifest{Kind: fakeKind, Category: contracts.CategoryBackend},
		Declaration: &contracts.BackendDeclaration{Transcripts: fakeTranscriptFormat{}},
	})
	t.Cleanup(func() { contracts.Default = previous })
}
