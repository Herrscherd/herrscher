package state

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/timeline"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/jsonl"
)

// KindTurnInterrupted marks the transcript entry that records a turn ended without a reply.
const KindTurnInterrupted = "turn_interrupted"

// ExchangeGenre names the kind of an exchange between a session and one of its sub-agents.
type ExchangeGenre string

// Exchange genres recorded on transcript entries that cross between a session and its sub-agents.
const (
	GenreConsigne    ExchangeGenre = "consigne"
	GenreCompteRendu ExchangeGenre = "compte_rendu"
	GenreFusion      ExchangeGenre = "fusion"
	GenreMessage     ExchangeGenre = "message"
)

// TranscriptEntry is one recorded turn side. Kept separate from the learning
// call-journal: this is the human-visible conversation, replayed as scrollback.
type TranscriptEntry struct {
	Ts        string        `json:"ts"`
	Role      string        `json:"role"`
	Text      string        `json:"text"`
	Displayed string        `json:"displayed,omitempty"`
	Cost      float64       `json:"cost,omitempty"`
	Kind      string        `json:"kind,omitempty"`
	TurnID    string        `json:"turn,omitempty"`
	Origin    string        `json:"origin,omitempty"`
	From      string        `json:"from,omitempty"`
	Genre     ExchangeGenre `json:"genre,omitempty"`
	// Per-turn usage, present on assistant entries. TokensOut is the turn's
	// output tokens; TokensIn the input; CacheRead/CacheCreate the prompt-cache
	// read/creation tokens; DurMs the turn's wall-clock duration in ms. All
	// omitempty so user turns and pre-usage transcripts stay compact.
	TokensIn    int                      `json:"tokens_in,omitempty"`
	TokensOut   int                      `json:"tokens_out,omitempty"`
	CacheRead   int                      `json:"cache_read,omitempty"`
	CacheCreate int                      `json:"cache_create,omitempty"`
	DurMs       int                      `json:"dur_ms,omitempty"`
	CtxTokens   int                      `json:"ctx_tokens,omitempty"`
	Tools       []timeline.Call          `json:"tools,omitempty"`
	Injected    []contracts.InjectedPart `json:"injected,omitempty"`
}

// ShownText is the text the human saw: Displayed when set, Text otherwise.
func (e TranscriptEntry) ShownText() string {
	if e.Displayed != "" {
		return e.Displayed
	}
	return e.Text
}

// TranscriptsDir returns the directory that holds the transcripts under dir.
func TranscriptsDir(dir string) string {
	return filepath.Join(dir, "transcripts")
}

// TranscriptPath returns the transcript path for session name under dir
// (dir/transcripts/<name>.jsonl), beside participants/<name>.log.
func TranscriptPath(dir, name string) string {
	return filepath.Join(TranscriptsDir(dir), name+TranscriptSuffix)
}

// TranscriptSuffix is the file name suffix of every session transcript.
const TranscriptSuffix = ".jsonl"

const (
	transcriptMaxBytes  = 4 << 20
	transcriptKeepBytes = transcriptMaxBytes / 2
)

var transcriptMu sync.Mutex

// AppendTranscript appends one JSON-line entry, then compacts the transcript to its newest entries once it passes transcriptMaxBytes. A line that a crash tore is skipped when the transcript is read.
func AppendTranscript(log *slog.Logger, path string, entry TranscriptEntry) error {
	if path == "" {
		return nil
	}
	transcriptMu.Lock()
	defer transcriptMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), privateDirMode); err != nil {
		return err
	}
	payload, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if _, err = jsonl.AppendLine(path, payload, privateFileMode); err != nil {
		return err
	}
	size, err := jsonl.New(path, privateFileMode, jsonl.Rotation{}).Size()
	if err != nil {
		return err
	}
	if size > transcriptMaxBytes {
		compactTranscript(log, path)
	}
	return nil
}

func compactTranscript(log *slog.Logger, path string) {
	all := ReadTranscript(log, path, 0)
	if len(all) == 0 {
		return
	}
	start := len(all) - 1
	total := 0
	for idx := len(all) - 1; idx >= 0; idx-- {
		payload, err := json.Marshal(all[idx])
		if err != nil {
			continue
		}
		size := len(payload) + 1
		if idx < len(all)-1 && total+size > transcriptKeepBytes {
			break
		}
		total += size
		start = idx
	}
	var out bytes.Buffer
	for idx := start; idx < len(all); idx++ {
		payload, err := json.Marshal(all[idx])
		if err != nil {
			continue
		}
		out.Write(append(payload, '\n'))
	}
	logFailure(log, "compact transcript", atomicfile.Write(path, out.Bytes(), privateFileMode))
}

// ReadTranscript returns entries in file order; when limit > 0, only the last
// limit. A missing file yields nil (best-effort observability, never an error).
// A bufio.Reader (not a Scanner) reads lines, so an oversized entry is parsed in
// full rather than silently dropped at a fixed token cap.
func ReadTranscript(log *slog.Logger, path string, limit int) []TranscriptEntry {
	if path == "" {
		return nil
	}
	lines, err := jsonl.Lines(path)
	if err != nil {
		logFailure(log, "read transcript", err)
		return nil
	}
	var out []TranscriptEntry
	for _, line := range lines {
		var entry TranscriptEntry
		if json.Unmarshal(line, &entry) == nil {
			out = append(out, entry)
		}
	}
	if limit > 0 && len(out) > limit {
		out = append([]TranscriptEntry(nil), out[len(out)-limit:]...)
	}
	return out
}

// MoveSessionFile moves a per-session file to the path its session's new name
// gives it. A missing source is not an error: a session renamed before it ever
// spoke has neither transcript nor journal to carry over.
func MoveSessionFile(oldPath, newPath string) error {
	if oldPath == "" || newPath == "" || oldPath == newPath {
		return nil
	}
	if _, err := os.Stat(oldPath); os.IsNotExist(err) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(newPath), privateDirMode); err != nil {
		return err
	}
	return os.Rename(oldPath, newPath)
}

// RemoveTranscript deletes the transcript at path. A missing file is not an
// error (called on real session removal to avoid leaking transcripts/*.jsonl).
func RemoveTranscript(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
