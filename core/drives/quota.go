package drives

import (
	"context"
	"maps"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"
)

const (
	unknownSession = "unknown"
	goneTreeSuffix = " (no longer held)"
)

// Directory is what the daemon knows of its sessions: each one held, with the
// session that delegated it, empty for none.
type Directory interface {
	Parents() map[string]string
}

// TreeRoots names the root of the delegation tree of every session of parents,
// walking each chain once. A parent the map does not hold ends the chain and
// names the tree, so the sessions it delegated stay one tree once it is gone. The
// members of a parent cycle, which only a hand edited state can hold, and the
// sessions under them, share the cycle member that sorts first, so a cycle
// can never split the quota of a tree.
func TreeRoots(parents map[string]string) map[string]string {
	roots := make(map[string]string, len(parents))
	for session := range parents {
		if _, done := roots[session]; done {
			continue
		}
		chain, root := chainToRoot(parents, roots, session)
		for _, member := range chain {
			roots[member] = root
		}
	}
	return roots
}

func chainToRoot(parents, roots map[string]string, session string) ([]string, string) {
	var chain []string
	onChain := make(map[string]int)
	current := session
	for {
		if known, done := roots[current]; done {
			return chain, known
		}
		if at, looped := onChain[current]; looped {
			return chain, slices.Min(chain[at:])
		}
		onChain[current] = len(chain)
		chain = append(chain, current)
		parent := parents[current]
		if parent == "" {
			return chain, current
		}
		if _, parentHeld := parents[parent]; !parentHeld {
			return chain, parent
		}
		current = parent
	}
}

func (s Service) sessions() []string {
	return slices.Collect(maps.Keys(s.directory.Parents()))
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
	roots := TreeRoots(s.directory.Parents())
	tree, held := roots[caller.Session]
	if !held {
		tree = caller.Session
	}
	if bytes := treeBytes(usage, roots, tree); bytes > TreeQuotaBytes {
		return &TreeQuotaError{Tree: tree, Bytes: bytes}
	}
	return nil
}

func (s Service) roomAfterCapPrune(ctx context.Context, now time.Time) (Usage, error) {
	journal := s.catalog.Journal()
	usage, err := s.usage.current(journal, now)
	if err != nil || usage.Total <= JournalMaxBytes || s.directory == nil {
		return usage, err
	}
	removal, pruneErr := journal.RemoveGone(ctx, s.sessions())
	if removal.Files > 0 || pruneErr != nil {
		if _, recordErr := s.recordPrune(ctx, "sessions gone from the daemon, at the size cap", removal, pruneErr); recordErr != nil {
			return Usage{}, recordErr
		}
	}
	return s.usage.current(journal, now)
}

func treeBytes(usage Usage, roots map[string]string, tree string) int64 {
	var held int64
	if _, rooted := roots[tree]; !rooted {
		held = usage.Keys[fileKey(tree)]
	}
	for session, root := range roots {
		if root == tree {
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
		parents := s.directory.Parents()
		for session, root := range TreeRoots(parents) {
			names[fileKey(session)] = session
			if _, held := parents[root]; !held {
				root += goneTreeSuffix
			}
			trees[fileKey(session)] = root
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
	removal, err := s.catalog.Journal().RemoveGone(ctx, s.sessions())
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
