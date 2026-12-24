package usage

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/declaration"
)

const (
	indexVersion   = 2
	seenKeyBytes   = 8
	indexSaveEvery = 30 * time.Second
	fnvOffset      = 14695981039346656037
	fnvPrime       = 1099511628211
)

var errNoTranscriptFormat = errors.New("usage transcript: the backend declares no transcript format")

// TranscriptSource is the home of a backend whose session transcripts are read: the profile folder the
// backend declares its transcripts under.
type TranscriptSource struct {
	Vendor  string
	Account string
	Home    string
}

func (s TranscriptSource) dir() (string, bool) {
	format, ok := transcriptFormatOf(s.Vendor)
	if !ok {
		return "", false
	}
	return format.Dir(s.Home)
}

func transcriptFormatOf(vendor string) (contracts.TranscriptFormat, bool) {
	decl, ok := declaration.Of(vendor)
	if !ok || decl.Transcripts == nil {
		return nil, false
	}
	return decl.Transcripts, true
}

// TranscriptIndex totals the tokens of the vendor transcripts by hour, session and model,
// and keeps the totals in a file of the state directory, so a transcript is read once
// and only its new lines afterwards. Scan runs from one goroutine at a time; View answers
// from the totals last published, never waiting on a scan.
type TranscriptIndex struct {
	Path string
	Now  func() time.Time
	Log  *slog.Logger

	scanMu         sync.Mutex
	loaded         bool
	byResolvedPath map[string]*transcriptFile
	seen           map[uint64]int64
	savedAt        time.Time
	changed        bool
	failedDirs     int

	mu        sync.Mutex
	published TranscriptView
}

// TranscriptView is what the last published scan knows, read in one piece so the
// records and the covered accounts always agree.
type TranscriptView struct {
	Records    []Record
	Covered    map[AccountKey]bool
	Scanned    bool
	Unreadable int
}

type transcriptFile struct {
	Vendor  string    `json:"vendor"`
	Account string    `json:"account,omitempty"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
	Offset  int64     `json:"offset"`
	Records []Record  `json:"records,omitempty"`

	State json.RawMessage `json:"state,omitempty"`
}

type indexFile struct {
	Version int                        `json:"version"`
	Files   map[string]*transcriptFile `json:"files"`
	Seen    []byte                     `json:"seen"`
}

// View is the totals of the hours that end after since, for the covered accounts only,
// with the covered accounts, whether a full scan has finished since the daemon started,
// and the number of transcripts or directories the last scan could not read.
func (x *TranscriptIndex) View(since time.Time) TranscriptView {
	from := since.UTC().Truncate(time.Hour)
	x.mu.Lock()
	defer x.mu.Unlock()
	view := x.published
	view.Covered = maps.Clone(view.Covered)
	view.Records = nil
	for index := range x.published.Records {
		record := x.published.Records[index]
		if view.Covered[AccountKey{Vendor: record.Vendor, Account: record.Account}] && !record.Time.Before(from) {
			view.Records = append(view.Records, record)
		}
	}
	return view
}

// Scan reads the new lines of every transcript of the sources, then saves the index when
// a transcript was read or something was pruned. A transcript two sources share through
// a link is read for the first source only. The totals are published after each source,
// and the index saved at most every indexSaveEvery while a long scan runs, so a stopped
// scan resumes where it was.
func (x *TranscriptIndex) Scan(ctx context.Context, sources []TranscriptSource) error {
	x.scanMu.Lock()
	defer x.scanMu.Unlock()
	x.load()
	x.failedDirs = 0
	covered := make(map[AccountKey]bool)
	dirs := make(map[string]bool)
	cutoff := x.Now().Add(-Retention)
	var scanErr error
	for _, source := range sources {
		dir, ok := source.dir()
		if !ok {
			continue
		}
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			x.failedDirs++
		}
		if err != nil || dirs[resolved] {
			continue
		}
		dirs[resolved] = true
		covered[AccountKey{Vendor: source.Vendor, Account: source.Account}] = true
		scanErr = x.scanDir(ctx, source, resolved, cutoff)
		x.publish(x.coveredWith(covered), false)
		if scanErr != nil {
			break
		}
	}
	x.prune(cutoff)
	x.publish(covered, scanErr == nil)
	return errors.Join(scanErr, x.saveChanged())
}

func (x *TranscriptIndex) coveredWith(scanned map[AccountKey]bool) map[AccountKey]bool {
	x.mu.Lock()
	merged := maps.Clone(x.published.Covered)
	x.mu.Unlock()
	if merged == nil {
		merged = make(map[AccountKey]bool)
	}
	maps.Copy(merged, scanned)
	return merged
}

func (x *TranscriptIndex) publish(covered map[AccountKey]bool, done bool) {
	var records []Record
	unreadable := x.failedDirs
	for _, file := range x.byResolvedPath {
		records = append(records, file.Records...)
		if file.Size < 0 && covered[AccountKey{Vendor: file.Vendor, Account: file.Account}] {
			unreadable++
		}
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.published = TranscriptView{
		Records:    records,
		Covered:    maps.Clone(covered),
		Scanned:    x.published.Scanned || done,
		Unreadable: unreadable,
	}
}

func (x *TranscriptIndex) scanDir(ctx context.Context, source TranscriptSource, dir string, cutoff time.Time) error {
	root, err := os.OpenRoot(dir)
	if x.failed(err) {
		return nil
	}
	walkErr := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if x.failed(walkErr) {
			return nil
		}
		info, ok := recentTranscript(name, entry, cutoff)
		if !ok {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		x.scanFile(ctx, source, root, name, info)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return x.saveEvery()
	})
	return errors.Join(walkErr, root.Close())
}

func (x *TranscriptIndex) failed(err error) bool {
	if err != nil {
		x.failedDirs++
	}
	return err != nil
}

func recentTranscript(name string, entry fs.DirEntry, cutoff time.Time) (fs.FileInfo, bool) {
	if entry.IsDir() || !strings.HasSuffix(name, fileExt) {
		return nil, false
	}
	info, err := entry.Info()
	return info, err == nil && !info.ModTime().Before(cutoff)
}

func (x *TranscriptIndex) scanFile(ctx context.Context, source TranscriptSource, root *os.Root, name string, info fs.FileInfo) {
	path := filepath.Join(root.Name(), name)
	known, ok := x.byResolvedPath[path]
	if ok && known.Size == info.Size() && known.ModTime.Equal(info.ModTime()) {
		return
	}
	x.changed = true
	appended := ok && continues(known, info.Size())
	if appended && info.Size() < known.Offset {
		known.Offset = 0
	}
	file := &transcriptFile{Vendor: source.Vendor, Account: source.Account}
	if appended {
		file = known
	}
	consumed, err := x.readFile(ctx, root, name, path, file)
	if errors.Is(err, contracts.ErrTranscriptState) {
		x.logger().Warn("usage transcript: saved state unreadable, the file is read again from its start", "file", path, "err", err)
		file = &transcriptFile{Vendor: source.Vendor, Account: source.Account}
	}
	file.Offset += consumed
	file.Size, file.ModTime = info.Size(), info.ModTime()
	if err != nil {
		file.Size = -1
	}
	x.byResolvedPath[path] = file
}

func (x *TranscriptIndex) logger() *slog.Logger {
	if x.Log != nil {
		return x.Log
	}
	return slog.New(slog.DiscardHandler)
}

func continues(known *transcriptFile, size int64) bool {
	format, ok := transcriptFormatOf(known.Vendor)
	if !ok {
		return false
	}
	if _, stateful := format.NewReader("").(contracts.StatefulTranscriptReader); !stateful {
		return true
	}
	return size >= known.Offset && len(known.State) > 0
}

func (x *TranscriptIndex) readFile(ctx context.Context, root *os.Root, name, path string, file *transcriptFile) (int64, error) {
	format, ok := transcriptFormatOf(file.Vendor)
	if !ok {
		return 0, errNoTranscriptFormat
	}
	reader, err := openReader(format, path, file)
	if err != nil {
		return 0, err
	}
	handle, err := root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("usage transcript: %w", err)
	}
	if _, err := handle.Seek(file.Offset, io.SeekStart); err != nil {
		return 0, errors.Join(fmt.Errorf("usage transcript: %w", err), handle.Close())
	}
	totals := newTally(file.Vendor, file.Account, file.Records)
	count := x.counter(totals)
	consumed, scanErr := scanTranscript(ctx, handle, func(line []byte) { reader.Line(line, count) })
	file.Records = totals.records
	return consumed, errors.Join(scanErr, keepState(reader, file), handle.Close())
}

func openReader(format contracts.TranscriptFormat, path string, file *transcriptFile) (contracts.TranscriptReader, error) {
	reader := format.NewReader(path)
	stateful, ok := reader.(contracts.StatefulTranscriptReader)
	if !ok || len(file.State) == 0 {
		return reader, nil
	}
	if err := stateful.Restore(file.State); err != nil {
		return nil, fmt.Errorf("usage transcript %s: %w", path, err)
	}
	return reader, nil
}

func keepState(reader contracts.TranscriptReader, file *transcriptFile) error {
	stateful, ok := reader.(contracts.StatefulTranscriptReader)
	if !ok {
		return nil
	}
	state, err := stateful.State()
	if err != nil {
		return fmt.Errorf("usage transcript state: %w", err)
	}
	file.State = state
	return nil
}

func (x *TranscriptIndex) counter(totals *tally) func(contracts.TokenEvent) {
	return func(event contracts.TokenEvent) {
		if event.DedupeKey != "" && !x.first(event.DedupeKey, event.At) {
			return
		}
		totals.add(event)
	}
}

func (x *TranscriptIndex) first(key string, seenAt time.Time) bool {
	sum := fnv64(key)
	if _, ok := x.seen[sum]; ok {
		return false
	}
	x.seen[sum] = seenAt.Unix()
	return true
}

func fnv64(text string) uint64 {
	sum := uint64(fnvOffset)
	for index := range len(text) {
		sum ^= uint64(text[index])
		sum *= fnvPrime
	}
	return sum
}

func (x *TranscriptIndex) prune(cutoff time.Time) {
	hour := cutoff.UTC().Truncate(time.Hour)
	for path, file := range x.byResolvedPath {
		if file.ModTime.Before(cutoff) {
			delete(x.byResolvedPath, path)
			x.changed = true
			continue
		}
		kept := slices.DeleteFunc(file.Records, func(record Record) bool { return record.Time.Before(hour) })
		x.changed = x.changed || len(kept) != len(file.Records)
		file.Records = kept
	}
	for key, seenAt := range x.seen {
		if seenAt < hour.Unix() {
			delete(x.seen, key)
			x.changed = true
		}
	}
}

func (x *TranscriptIndex) load() {
	if x.loaded {
		return
	}
	x.loaded = true
	x.byResolvedPath = make(map[string]*transcriptFile)
	x.seen = make(map[uint64]int64)
	raw, err := os.ReadFile(x.Path)
	if err != nil {
		return
	}
	var saved indexFile
	if json.Unmarshal(raw, &saved) != nil || saved.Version != indexVersion || saved.Files == nil {
		return
	}
	x.byResolvedPath = saved.Files
	for rest := saved.Seen; len(rest) > seenKeyBytes; {
		seenAt, read := binary.Varint(rest[seenKeyBytes:])
		if read <= 0 {
			return
		}
		x.seen[binary.LittleEndian.Uint64(rest)] = seenAt
		rest = rest[seenKeyBytes+read:]
	}
}

func (x *TranscriptIndex) saveEvery() error {
	if x.Now().Sub(x.savedAt) < indexSaveEvery {
		return nil
	}
	return x.saveChanged()
}

func (x *TranscriptIndex) saveChanged() error {
	if !x.changed {
		return nil
	}
	return x.save()
}

func (x *TranscriptIndex) save() error {
	x.savedAt = x.Now()
	seen := make([]byte, 0, len(x.seen)*(seenKeyBytes+binary.MaxVarintLen64))
	for key, seenAt := range x.seen {
		seen = binary.LittleEndian.AppendUint64(seen, key)
		seen = binary.AppendVarint(seen, seenAt)
	}
	raw, err := json.Marshal(indexFile{Version: indexVersion, Files: x.byResolvedPath, Seen: seen})
	if err != nil {
		return fmt.Errorf("usage transcript index: %w", err)
	}
	if err := writeAtomic(x.Path, raw); err != nil {
		return err
	}
	x.changed = false
	return nil
}
