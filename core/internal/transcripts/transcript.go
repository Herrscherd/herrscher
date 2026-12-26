package transcripts

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/timeline"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/jsonl"
)

// KindTurnInterrupted marks the transcript entry that records a turn ended without a reply.
const KindTurnInterrupted = "turn_interrupted"

// Entry is one recorded turn side of the conversation a human sees.
type Entry struct {
	Ts          string                   `json:"ts"`
	Role        string                   `json:"role"`
	Text        string                   `json:"text"`
	Displayed   string                   `json:"displayed,omitempty"`
	Cost        float64                  `json:"cost,omitempty"`
	Kind        string                   `json:"kind,omitempty"`
	TurnID      string                   `json:"turn,omitempty"`
	Origin      string                   `json:"origin,omitempty"`
	From        string                   `json:"from,omitempty"`
	Genre       exchange.Genre           `json:"genre,omitempty"`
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
func (e Entry) ShownText() string {
	if e.Displayed != "" {
		return e.Displayed
	}
	return e.Text
}

// Dir returns the directory that holds the transcripts under dir.
func Dir(dir string) string {
	return filepath.Join(dir, "transcripts")
}

// Path returns the transcript path for session name under dir
// (dir/transcripts/<name>.jsonl), beside its other journals.
func Path(dir, name string) string {
	return filepath.Join(Dir(dir), name+Suffix)
}

// Suffix is the file name suffix of every session transcript.
const Suffix = ".jsonl"

const (
	dirMode  = 0o750
	fileMode = 0o600

	transcriptMaxBytes  = 4 << 20
	transcriptKeepBytes = transcriptMaxBytes / 2
)

var transcriptMu sync.Mutex

// Append appends one JSON-line entry, then compacts the transcript to its newest entries once it passes transcriptMaxBytes. A line that a crash tore is skipped when the transcript is read.
func Append(log *slog.Logger, path string, entry Entry) error {
	if path == "" {
		return nil
	}
	transcriptMu.Lock()
	defer transcriptMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	payload, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if _, err = jsonl.AppendLine(path, payload, fileMode); err != nil {
		return err
	}
	size, err := jsonl.New(path, fileMode, jsonl.Rotation{}).Size()
	if err != nil {
		return err
	}
	if size > transcriptMaxBytes {
		compactTranscript(log, path)
	}
	return nil
}

func compactTranscript(log *slog.Logger, path string) {
	all := Read(log, path, 0)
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
	logFailure(log, "compact transcript", atomicfile.Write(path, out.Bytes(), fileMode))
}

// Read returns entries in file order; when limit > 0, only the last
// limit. A missing file yields nil (best-effort observability, never an error).
// A bufio.Reader (not a Scanner) reads lines, so an oversized entry is parsed in
// full rather than silently dropped at a fixed token cap.
func Read(log *slog.Logger, path string, limit int) []Entry {
	if path == "" {
		return nil
	}
	lines, err := jsonl.Lines(path)
	if err != nil {
		logFailure(log, "read transcript", err)
		return nil
	}
	var out []Entry
	for _, line := range lines {
		var entry Entry
		if json.Unmarshal(line, &entry) == nil {
			out = append(out, entry)
		}
	}
	if limit > 0 && len(out) > limit {
		out = append([]Entry(nil), out[len(out)-limit:]...)
	}
	return out
}

// Remove deletes the transcript at path. A missing file is not an
// error (called on real session removal to avoid leaking transcripts/*.jsonl).
func Remove(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func closeLogged(log *slog.Logger, closer io.Closer) {
	logFailure(log, "close", closer.Close())
}

func logFailure(log *slog.Logger, action string, err error) {
	if err != nil {
		log.Debug("transcript best-effort step failed", "action", action, "err", err)
	}
}
