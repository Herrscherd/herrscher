package drives

import (
	"context"
	"sort"
	"strconv"
	"sync"
	"time"
)

const unknownSession = "unknown"

// Directory is what the daemon knows of its sessions: their names, and the
// root of the delegation tree each one belongs to.
type Directory interface {
	Sessions() []string
	Root(session string) string
}

type usageCache struct {
	mu       sync.Mutex
	measured time.Time
	usage    Usage
	valid    bool
}

func newUsageCache() *usageCache {
	return &usageCache{}
}

func (c *usageCache) current(journal Journal, now time.Time) (Usage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.valid && now.Sub(c.measured) < UsageRefresh && !now.Before(c.measured) {
		return c.usage, nil
	}
	usage, err := journal.Measure()
	if err != nil {
		return Usage{}, err
	}
	c.usage, c.measured, c.valid = usage, now, true
	return usage, nil
}

func (c *usageCache) add(key string, bytes int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.valid {
		return
	}
	c.usage.Keys[key] += bytes
	c.usage.Total += bytes
}

func (c *usageCache) forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.valid = false
}

func (s Service) checkRoom(ctx context.Context, caller Caller, now time.Time) error {
	if caller.isOperator() {
		return nil
	}
	usage, err := s.roomAfterCapPrune(ctx, now)
	if err != nil {
		return err
	}
	if usage.Total > JournalMaxBytes {
		return ErrJournalFull
	}
	if s.directory == nil {
		return nil
	}
	tree := s.directory.Root(caller.Session)
	if held := s.treeBytes(usage, tree); held > TreeQuotaBytes {
		return &TreeQuotaError{Tree: tree, Bytes: held}
	}
	return nil
}

func (s Service) roomAfterCapPrune(ctx context.Context, now time.Time) (Usage, error) {
	journal := s.catalog.Journal()
	usage, err := s.usage.current(journal, now)
	if err != nil || usage.Total <= JournalMaxBytes || s.directory == nil {
		return usage, err
	}
	removal, pruneErr := journal.RemoveGone(ctx, s.directory.Sessions())
	if removal.Files > 0 || pruneErr != nil {
		if _, recordErr := s.recordPrune(ctx, "sessions gone from the daemon, at the size cap", removal, pruneErr); recordErr != nil {
			return Usage{}, recordErr
		}
	}
	return s.usage.current(journal, now)
}

func (s Service) treeBytes(usage Usage, tree string) int64 {
	var held int64
	for _, session := range s.directory.Sessions() {
		if s.directory.Root(session) == tree {
			held += usage.Keys[fileKey(session)]
		}
	}
	return held
}

// SessionUsage is the journal one session holds, under the root of its tree.
type SessionUsage struct {
	Session string `json:"session"`
	Tree    string `json:"tree"`
	Bytes   int64  `json:"bytes"`
}

// Report is the size of the journal per session, per delegation tree and in all.
type Report struct {
	Sessions []SessionUsage   `json:"sessions"`
	Trees    map[string]int64 `json:"trees"`
	Total    int64            `json:"total"`
}

// Usage measures the journal and names each file key through the sessions the
// daemon holds; the files of a session it no longer holds are unknown.
func (s Service) Usage() (Report, error) {
	usage, err := s.catalog.Journal().Measure()
	if err != nil {
		return Report{}, err
	}
	names := map[string]string{fileKey(""): operatorFile}
	trees := map[string]string{fileKey(""): operatorFile}
	if s.directory != nil {
		for _, session := range s.directory.Sessions() {
			names[fileKey(session)] = session
			trees[fileKey(session)] = s.directory.Root(session)
		}
	}
	report := Report{Trees: make(map[string]int64), Total: usage.Total}
	unknown := 0
	for key, bytes := range usage.Keys {
		name, known := names[key]
		tree := trees[key]
		if !known {
			unknown++
			name, tree = unknownSession+" "+strconv.Itoa(unknown)+" ("+key+")", unknownSession
		}
		report.Sessions = append(report.Sessions, SessionUsage{Session: name, Tree: tree, Bytes: bytes})
		report.Trees[tree] += bytes
	}
	sort.Slice(report.Sessions, func(left, right int) bool { return report.Sessions[left].Bytes > report.Sessions[right].Bytes })
	return report, nil
}

// PruneSession removes the journal of one session, and records the removal in the operator's journal.
func (s Service) PruneSession(ctx context.Context, session string) (Removal, error) {
	removal, err := s.catalog.Journal().RemoveSession(ctx, session)
	return s.recordPrune(ctx, "session "+session, removal, err)
}

// PruneGone removes the journal of every session the daemon no longer holds, and records the removal.
func (s Service) PruneGone(ctx context.Context) (Removal, error) {
	if s.directory == nil {
		return Removal{}, ErrNoDirectory
	}
	removal, err := s.catalog.Journal().RemoveGone(ctx, s.directory.Sessions())
	return s.recordPrune(ctx, "sessions gone from the daemon", removal, err)
}

func (s Service) recordPrune(ctx context.Context, what string, removal Removal, err error) (Removal, error) {
	s.usage.forget()
	if err != nil {
		return removal, err
	}
	reason := "pruned the journal of " + what + ": " + strconv.Itoa(removal.Files) + " files, " + strconv.FormatInt(removal.Bytes, 10) + " bytes"
	if appendErr := s.append(ctx, Caller{}, Entry{Drive: "*", Path: what, Op: OpPrune, Outcome: OutcomeDone, Bytes: removal.Bytes, Reason: reason}); appendErr != nil {
		return removal, &JournalError{Op: OpPrune, Cause: appendErr}
	}
	return removal, nil
}
