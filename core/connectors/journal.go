package connectors

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/jsonl"
)

const (
	journalRotateBytes = 4 << 20
	// JournalGenerations is how many rotated files each journal file keeps beside the current one.
	JournalGenerations = 8
	// RefusalsPerWindow is how many refusals of one session the journal records in each Window.
	RefusalsPerWindow = 60
	// OperationsPerWindow is how many listings, reads and writes one session runs in each Window; past it, the next is refused before it runs.
	OperationsPerWindow = 600
	// Window is the span over which the refusals and the operations of one session are counted.
	Window         = time.Minute
	lockFile       = "journal.lock"
	ratesFile      = "session-rates.json"
	activitySuffix = ".jsonl"
	writesSuffix   = ".writes.jsonl"
	operatorFile   = "operator"
	sessionPrefix  = "session-"
	sessionKeyHex  = 16
	suppressedKept = 24 * time.Hour
	// JournalRetention is how long the files of a session gone from the daemon, and idle as a whole, are kept. The operator's files are never removed.
	JournalRetention = 30 * 24 * time.Hour
	// JournalMaxBytes is the size of the whole journal past which the files of the sessions gone from the daemon are pruned at once, then every session operation is refused.
	JournalMaxBytes = 512 << 20
	// TreeQuotaBytes is the journal one delegation tree may hold before its sessions are refused.
	TreeQuotaBytes = 128 << 20
	// UsageRefresh is how long a measure of the journal's size is trusted before the files are measured again.
	UsageRefresh = time.Minute
	pruneMarker  = "pruned-at"
	pruneEvery   = time.Hour
)

// OperationCapError reports a session that ran OperationsPerWindow operations
// within Window: the next one is refused before it runs, so nothing runs
// unrecorded.
type OperationCapError struct {
	Family string
	Limit  int
	Window time.Duration
}

func (e *OperationCapError) Error() string {
	return fmt.Sprintf("this session ran %d %s operations within %s: wait before the next one", e.Limit, e.Family, e.Window)
}

// ErrOperatorJournal reports a prune asked for the operator's files, which are never removed.
var ErrOperatorJournal = localized.NewSentinel(clitext.HostFaultConnectorOperatorJournal, "the operator's journal is never pruned")

// ErrJournalFull reports a journal past JournalMaxBytes even after the files
// of the sessions gone from the daemon were pruned: every session operation is
// refused, since herrscher never deletes a record on its own to make room. It
// comes inside a [*JournalFullError].
var ErrJournalFull = errors.New("the journal is full")

// JournalFullError reports the journal of a family past JournalMaxBytes.
type JournalFullError struct {
	Family string
}

func (e *JournalFullError) Error() string {
	return fmt.Sprintf("the %s journal is full: the operator sees what fills it with `herrscher %s usage` and makes room with `herrscher %s prune --session <name>`", e.Family, e.Family, e.Family)
}

// Unwrap returns [ErrJournalFull].
func (e *JournalFullError) Unwrap() error { return ErrJournalFull }

// TreeQuotaError reports a delegation tree whose sessions hold more than
// TreeQuotaBytes of journal: its sessions are refused, every other tree and
// the operator keep working.
type TreeQuotaError struct {
	Family string
	Tree   string
	Bytes  int64
}

func (e *TreeQuotaError) Error() string {
	return fmt.Sprintf("the sessions under %q hold %d bytes of %s journal, past their %d: the operator sees them with `herrscher %s usage` and makes room with `herrscher %s prune --session <name>`", e.Tree, e.Bytes, e.Family, TreeQuotaBytes, e.Family, e.Family)
}

// Op is what a journal entry records: the name of an operation of the
// connector, or one of the host's own.
type Op string

const (
	// OpPrune is the operator removing the journal of sessions.
	OpPrune Op = "prune"
	// OpAdd is a session connecting an instance, or asking the operator to.
	OpAdd Op = "add"
)

// Reason is the closed code of why a journaled operation was refused, failed or pruned; the operator's language renders it.
type Reason string

const (
	// ReasonRefused is an operation the access of the agent or the operator refused, for a cause the code does not name.
	ReasonRefused Reason = "refused"
	// ReasonOperatorOnly is an operation only the operator runs.
	ReasonOperatorOnly Reason = "operator_only"
	// ReasonOperatorOnlyParam is an operation a session called with a parameter only the operator gives.
	ReasonOperatorOnlyParam Reason = "operator_only_param"
	// ReasonJournalFull is an operation the full journal could not record.
	ReasonJournalFull Reason = "journal_full"
	// ReasonFailed is an operation the connector could not carry out, for a cause the code does not name.
	ReasonFailed Reason = "failed"
	// ReasonCopyNotPlaced is a copy whose staged file could not take the place of its target.
	ReasonCopyNotPlaced Reason = "copy_not_placed"
	// ReasonPruned is a prune of the journal, whose removed files the entry counts.
	ReasonPruned Reason = "pruned"
	// ReasonPathNotUTF8 is a local file name that is not valid UTF-8.
	ReasonPathNotUTF8 Reason = "path_not_utf8"
	// ReasonPathControl is a local file name holding a control character.
	ReasonPathControl Reason = "path_control"
	// ReasonPathInvisible is a local file name holding an invisible or format character.
	ReasonPathInvisible Reason = "path_invisible"
	// ReasonLocalSymlink is a session path that goes through a symbolic link.
	ReasonLocalSymlink Reason = "local_symlink"
	// ReasonLocalShortName is a session path with a segment shaped like a Windows short name.
	ReasonLocalShortName Reason = "local_short_name"
	// ReasonLocalPathProtected is a session path under .git or a file herrscher writes for the agent.
	ReasonLocalPathProtected Reason = "local_path_protected"
	// ReasonLocalPathOutside is a path that leaves the worktree of its session, or an operator path that is not absolute.
	ReasonLocalPathOutside Reason = "local_path_outside"
	// ReasonUnknownOperation is a request for an operation the connector does not declare; its name is not journaled.
	ReasonUnknownOperation Reason = "unknown_operation"
)

// Outcome is how a journaled operation ended.
type Outcome string

const (
	// OutcomeDone is an operation that ran.
	OutcomeDone Outcome = "done"
	// OutcomeRefused is an operation the access of the agent or the operator refused.
	OutcomeRefused Outcome = "refused"
	// OutcomeFailed is an operation the connector could not carry out.
	OutcomeFailed Outcome = "failed"
	// OutcomeUnsent is a write that failed before anything reached the service, such as a missing source.
	OutcomeUnsent Outcome = "unsent"
	// OutcomeRequested is an instance a session asked the operator to connect from a terminal, nothing recorded yet.
	OutcomeRequested Outcome = "requested"
)

// Entry is one line of the journal. Incarnation is the identity of the
// session that ran it, which no later session of the same name shares; Session
// is its name then, kept for display. Suppressed counts the refusals of the
// same session left out just before it, past RefusalsPerWindow. Path is the
// first path of the call; Paths holds every path of a call that names more
// than one, each whole, so a path holding a space stays one path. Instance
// is the drive instance the call went through.
type Entry struct {
	Time        time.Time `json:"time"`
	Incarnation string    `json:"incarnation,omitempty"`
	Session     string    `json:"session,omitempty"`
	Agent       string    `json:"agent,omitempty"`
	Instance    string    `json:"drive"`
	Path        string    `json:"path,omitempty"`
	Paths       []string  `json:"paths,omitempty"`
	Op          Op        `json:"op"`
	Bytes       int64     `json:"bytes,omitempty"`
	Outcome     Outcome   `json:"outcome"`
	Reason      Reason    `json:"reason,omitempty"`
	Cause       string    `json:"cause,omitempty"`
	Count       int       `json:"count,omitempty"`
	Suppressed  int       `json:"suppressed,omitempty"`
	changes     bool
}

func (e *Entry) carriesNoData() bool {
	return e.Outcome == OutcomeRefused || e.Outcome == OutcomeUnsent
}

func (e *Entry) reachedTheServiceAsWrite() bool {
	return e.changes && (e.Outcome == OutcomeDone || e.Outcome == OutcomeFailed)
}

// Filter narrows a journal read. An empty field matches every entry.
// Incarnation reads the files of one session alone; Session matches the name
// an entry was written under, which several sessions may have held in turn.
type Filter struct {
	Instance    string
	Agent       string
	Session     string
	Incarnation string
}

func (f Filter) matches(entry *Entry) bool {
	return (f.Instance == "" || f.Instance == entry.Instance) &&
		(f.Agent == "" || f.Agent == entry.Agent) &&
		(f.Session == "" || f.Session == entry.Session) &&
		(f.Incarnation == "" || f.Incarnation == entry.Incarnation)
}

// Log is what a journal read found: the entries, and the lines it could not read.
type Log struct {
	Entries    []Entry
	Unreadable int
}

// Journal is the append only record of what sessions read and wrote on the
// instances of one family. Each session, and the operator, has files of its
// own, so one session can only ever rotate its own history away. Every
// operation that ran is recorded; writes that reached the service go to a
// file of their own, which nothing else fills. Only the entries that carry no data, the
// refusals and the writes that never left the machine, are capped at
// RefusalsPerWindow per session. Each file keeps JournalGenerations rotated
// ones beside it.
type Journal struct {
	dir    string
	family string
}

type sessionRate struct {
	Start      time.Time `json:"start"`
	Operations int       `json:"operations"`
	Refusals   int       `json:"refusals"`
	Suppressed int       `json:"suppressed"`
}

func fileKey(incarnation string) string {
	if incarnation == "" {
		return operatorFile
	}
	sum := sha256.Sum256([]byte(incarnation))
	return sessionPrefix + hex.EncodeToString(sum[:])[:sessionKeyHex]
}

// Reserve counts one operation of the session of incarnation and refuses it
// with an OperationCapError past OperationsPerWindow, before anything runs. The
// operator, with no incarnation, is never capped.
func (j Journal) Reserve(ctx context.Context, incarnation string, now time.Time) error {
	if incarnation == "" {
		return nil
	}
	root, release, err := j.lock(ctx)
	if err != nil {
		return err
	}
	defer release()
	rates, err := j.loadRates(root)
	if err != nil {
		return err
	}
	rate := current(rates[incarnation], now)
	if rate.Operations >= OperationsPerWindow {
		return &OperationCapError{Family: j.family, Limit: OperationsPerWindow, Window: Window}
	}
	rate.Operations++
	rates[incarnation] = rate
	return j.saveRates(root, prune(rates, incarnation, now))
}

// Append records one entry. It fails when the entry could not be written, and
// a caller that ran an operation reports that failure instead of its result.
func (j Journal) Append(ctx context.Context, entry Entry) error {
	_, err := j.appendSized(ctx, entry)
	return err
}

func (j Journal) appendSized(ctx context.Context, entry Entry) (int64, error) {
	root, release, err := j.lock(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	if entry.carriesNoData() && entry.Incarnation != "" {
		keep, admitErr := j.admitRefusal(root, &entry)
		if admitErr != nil || !keep {
			return 0, admitErr
		}
	}
	name := fileKey(entry.Incarnation) + activitySuffix
	if entry.reachedTheServiceAsWrite() {
		name = fileKey(entry.Incarnation) + writesSuffix
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return 0, err
	}
	appended, err := jsonl.AppendRotatedIn(root, name, line, fileMode, entryRotation())
	if appended.RotationDeferred != nil {
		slog.Warn("connector journal rotation deferred", "family", j.family, "err", appended.RotationDeferred)
	}
	return int64(appended.Written), err
}

func entryRotation() jsonl.Rotation {
	return jsonl.Rotation{Bytes: journalRotateBytes, Generations: JournalGenerations}
}

func (j Journal) lock(ctx context.Context) (*os.Root, func(), error) {
	if err := os.MkdirAll(j.dir, dirMode); err != nil {
		return nil, nil, err
	}
	return lockDirIn(ctx, j.dir, lockFile)
}

func (j Journal) admitRefusal(root *os.Root, entry *Entry) (bool, error) {
	rates, err := j.loadRates(root)
	if err != nil {
		return false, err
	}
	rate := current(rates[entry.Incarnation], entry.Time)
	keep := rate.Refusals < RefusalsPerWindow
	if keep {
		rate.Refusals++
		entry.Suppressed, rate.Suppressed = rate.Suppressed, 0
	} else {
		rate.Suppressed++
	}
	rates[entry.Incarnation] = rate
	return keep, j.saveRates(root, prune(rates, entry.Incarnation, entry.Time))
}

func current(rate sessionRate, now time.Time) sessionRate {
	if windowEnded(rate, now) {
		rate.Start, rate.Operations, rate.Refusals = now, 0, 0
	}
	return rate
}

func prune(rates map[string]sessionRate, keep string, now time.Time) map[string]sessionRate {
	for session, rate := range rates {
		if session != keep && windowEnded(rate, now) && (rate.Suppressed == 0 || now.Sub(rate.Start) > suppressedKept) {
			delete(rates, session)
		}
	}
	return rates
}

func windowEnded(rate sessionRate, now time.Time) bool {
	return now.Sub(rate.Start) >= Window || now.Before(rate.Start)
}

func (j Journal) loadRates(root *os.Root) (map[string]sessionRate, error) {
	rates := make(map[string]sessionRate)
	raw, err := root.ReadFile(ratesFile)
	if errors.Is(err, fs.ErrNotExist) {
		return rates, nil
	}
	if err != nil {
		return nil, err
	}
	if decodeErr := json.Unmarshal(raw, &rates); decodeErr != nil {
		slog.Warn("connector session rates unreadable, counting again", "family", j.family, "err", decodeErr)
		return make(map[string]sessionRate), nil
	}
	return rates, nil
}

func (j Journal) saveRates(root *os.Root, rates map[string]sessionRate) error {
	raw, err := json.Marshal(rates)
	if err != nil {
		return err
	}
	return atomicfile.WriteIn(root, ratesFile, raw, fileMode)
}

// Read returns the last entries that match filter, oldest first, at most
// limit of them, or all of them when limit is 0. A filter on a session reads
// that session's files alone. Files are read from the most recently written,
// each newest first, and the reading stops once no file left can hold an entry
// newer than the ones it keeps.
func (j Journal) Read(filter Filter, limit int) (Log, error) {
	files, err := j.files(filter.Incarnation)
	if err != nil {
		return Log{}, err
	}
	var log Log
	var merged []Entry
	for _, file := range files {
		if limit > 0 && len(merged) >= limit && file.modified.Before(merged[limit-1].Time) {
			break
		}
		found, readErr := newestEntries(file.path, filter, limit, &log)
		if readErr != nil {
			return Log{}, readErr
		}
		merged = append(merged, found...)
		slices.SortStableFunc(merged, func(left, right Entry) int { return right.Time.Compare(left.Time) })
	}
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	slices.Reverse(merged)
	log.Entries = merged
	return log, nil
}

func (j Journal) files(incarnation string) ([]journalFile, error) {
	found, err := j.journalFiles()
	if err != nil {
		return nil, err
	}
	key := fileKey(incarnation)
	bases := make(map[string]journalFile)
	for _, file := range found {
		if incarnation != "" && file.key() != key {
			continue
		}
		base := file.base()
		if known, seen := bases[base]; !seen || file.modified.After(known.modified) {
			bases[base] = journalFile{path: base, modified: file.modified}
		}
	}
	grouped := slices.Collect(maps.Values(bases))
	slices.SortFunc(grouped, func(left, right journalFile) int { return right.modified.Compare(left.modified) })
	return grouped, nil
}

type journalFile struct {
	path     string
	size     int64
	modified time.Time
}

func (f journalFile) base() string {
	if dot := strings.LastIndexByte(f.path, '.'); dot > 0 && !strings.HasSuffix(f.path, activitySuffix) {
		if _, err := strconv.Atoi(f.path[dot+1:]); err == nil {
			return f.path[:dot]
		}
	}
	return f.path
}

func (f journalFile) key() string {
	name := filepath.Base(f.path)
	key, _, _ := strings.Cut(name, ".")
	return key
}

func (j Journal) journalFiles() ([]journalFile, error) {
	entries, err := os.ReadDir(j.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []journalFile
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.Contains(name, ".jsonl") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, journalFile{path: filepath.Join(j.dir, name), size: info.Size(), modified: info.ModTime()})
	}
	return files, nil
}

// Usage is the size of the journal: per file key, a session's hashed name or
// the operator's, and in all.
type Usage struct {
	Keys  map[string]int64
	Total int64
}

// Measure sizes every file of the journal.
func (j Journal) Measure() (Usage, error) {
	files, err := j.journalFiles()
	if err != nil {
		return Usage{}, err
	}
	usage := Usage{Keys: make(map[string]int64)}
	for _, file := range files {
		usage.Keys[file.key()] += file.size
		usage.Total += file.size
	}
	return usage, nil
}

// Removal is what a prune took away: the file keys, the files and their bytes.
type Removal struct {
	Keys  []string
	Files int
	Bytes int64
}

// RemoveSession removes every file of the session of incarnation. The operator's files are never removed.
func (j Journal) RemoveSession(ctx context.Context, incarnation string) (Removal, error) {
	if incarnation == "" {
		return Removal{}, ErrOperatorJournal
	}
	key := fileKey(incarnation)
	return j.remove(ctx, func(candidate string) bool { return candidate == key })
}

// RemoveGone removes every file of the sessions whose incarnation live does not hold. The operator's files are never removed.
func (j Journal) RemoveGone(ctx context.Context, live []string) (Removal, error) {
	kept := make(map[string]bool, len(live))
	for _, incarnation := range live {
		kept[fileKey(incarnation)] = true
	}
	return j.remove(ctx, func(candidate string) bool { return !kept[candidate] })
}

func (j Journal) remove(ctx context.Context, drop func(string) bool) (Removal, error) {
	root, release, err := j.lock(ctx)
	if err != nil {
		return Removal{}, err
	}
	defer release()
	files, err := j.journalFiles()
	if err != nil {
		return Removal{}, err
	}
	var removal Removal
	for _, file := range files {
		key := file.key()
		if key == operatorFile || !drop(key) {
			continue
		}
		if err := root.Remove(filepath.Base(file.path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return removal, err
		}
		if !slices.Contains(removal.Keys, key) {
			removal.Keys = append(removal.Keys, key)
		}
		removal.Files++
		removal.Bytes += file.size
	}
	return removal, nil
}

// PruneWhenDue prunes the journal at most once an hour. live lists the incarnations of the
// sessions the daemon still holds, whose files are never removed whatever the
// clock says; nil means the caller does not know them.
func (j Journal) PruneWhenDue(ctx context.Context, now time.Time, live []string) error {
	root, release, err := j.lock(ctx)
	if err != nil {
		return err
	}
	defer release()
	if info, statErr := root.Stat(pruneMarker); statErr == nil && now.Sub(info.ModTime()) < pruneEvery && !now.Before(info.ModTime()) {
		return nil
	}
	if pruneErr := j.pruneFiles(root, now, live); pruneErr != nil {
		return pruneErr
	}
	if writeErr := atomicfile.WriteIn(root, pruneMarker, nil, fileMode); writeErr != nil {
		return writeErr
	}
	return root.Chtimes(pruneMarker, now, now)
}

func (j Journal) pruneFiles(root *os.Root, now time.Time, live []string) error {
	files, err := j.journalFiles()
	if err != nil {
		return err
	}
	kept := make(map[string]bool, len(live))
	for _, incarnation := range live {
		kept[fileKey(incarnation)] = true
	}
	newest := make(map[string]time.Time)
	for _, file := range files {
		if key := file.key(); file.modified.After(newest[key]) {
			newest[key] = file.modified
		}
	}
	removed := make(map[string]bool)
	for _, file := range files {
		key := file.key()
		if key == operatorFile || kept[key] || now.Sub(newest[key]) <= JournalRetention {
			continue
		}
		if err := root.Remove(filepath.Base(file.path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		removed[key] = true
	}
	return j.forgetLineage(root, func(incarnation string) bool {
		key := fileKey(incarnation)
		_, hadFiles := newest[key]
		return !kept[key] && (removed[key] || !hadFiles)
	})
}

func (j Journal) forgetLineage(root *os.Root, gone func(string) bool) error {
	records, err := j.loadLineage(root)
	if err != nil {
		return err
	}
	changed := false
	for incarnation := range records {
		if gone(incarnation) {
			delete(records, incarnation)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return j.saveLineage(root, records)
}

func newestEntries(path string, filter Filter, limit int, log *Log) ([]Entry, error) {
	var found []Entry
	files := jsonl.New(path, fileMode, entryRotation()).Files()
	for index := len(files) - 1; index >= 0; index-- {
		lines, err := jsonl.Lines(files[index])
		if err != nil {
			return nil, err
		}
		for line := len(lines) - 1; line >= 0; line-- {
			if limit > 0 && len(found) == limit {
				return found, nil
			}
			found = appendMatch(found, lines[line], filter, log)
		}
	}
	return found, nil
}

func appendMatch(found []Entry, line []byte, filter Filter, log *Log) []Entry {
	if len(bytes.TrimSpace(line)) == 0 {
		return found
	}
	var entry Entry
	if json.Unmarshal(line, &entry) != nil {
		log.Unreadable++
		return found
	}
	if filter.matches(&entry) {
		found = append(found, entry)
	}
	return found
}
