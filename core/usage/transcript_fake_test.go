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
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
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

func (fakeTranscriptFormat) NewReader(string) backend.TranscriptReader {
	return &fakeTranscriptReader{}
}

type fakeTranscriptReader struct {
	Lines int64 `json:"lines"`
}

func (r *fakeTranscriptReader) Line(line []byte, emit func(backend.TokenEvent)) {
	key, value, found := strings.Cut(strings.TrimSpace(string(line)), " ")
	tokens, err := strconv.ParseInt(value, 10, 64)
	if !found || err != nil {
		return
	}
	event := backend.TokenEvent{At: fakeAt(), Session: "s", Model: "m", In: tokens, Out: r.Lines}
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
		return fmt.Errorf("%w: %w", backend.ErrTranscriptState, err)
	}
	*r = restored
	return nil
}

func registerFakeBackend(t *testing.T) {
	t.Helper()
	previous := plugin.Default
	plugin.Default = plugin.Registry{}
	plugin.Default.Register(plugin.Plugin{
		Manifest:    contracts.Manifest{Kind: fakeKind, Category: contracts.CategoryBackend},
		Declaration: &backend.Declaration{Transcripts: fakeTranscriptFormat{}},
	})
	t.Cleanup(func() { plugin.Default = previous })
}
