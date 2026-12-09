package connectors

import (
	"context"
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

// Held is one session the daemon holds: its name, its incarnation, the
// identity no later session of the same name shares, and the name of the
// session that delegated it, empty for none.
type Held struct {
	Name        string
	Incarnation string
	Parent      string
}

// Directory is what the daemon knows of its sessions.
type Directory interface {
	Held() []Held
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

func (s Service) liveIncarnations() []string {
	held := s.directory.Held()
	live := make([]string, 0, len(held))
	for _, session := range held {
		live = append(live, session.Incarnation)
	}
	return live
}

func (s Service) heldNamed(name string) (Held, bool) {
	for _, session := range s.directory.Held() {
		if session.Name == name {
			return session, true
		}
	}
	return Held{}, false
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
		return &JournalFullError{Family: s.catalog.family}
	}
	if s.directory == nil {
		return nil
	}
	lineage, err := s.lineage(ctx)
	if err != nil {
		return err
	}
	roots := TreeRoots(lineage.parents())
	tree, rooted := roots[caller.Incarnation]
	if !rooted {
		tree = caller.Incarnation
	}
	if bytes := treeBytes(usage, roots, tree); bytes > TreeQuotaBytes {
		return &TreeQuotaError{Family: s.catalog.family, Tree: lineage.treeName(tree), Bytes: bytes}
	}
	return nil
}

func (s Service) roomAfterCapPrune(ctx context.Context, now time.Time) (Usage, error) {
	journal := s.catalog.Journal()
	usage, err := s.usage.current(journal, now)
	if err != nil || usage.Total <= JournalMaxBytes || s.directory == nil {
		return usage, err
	}
	removal, pruneErr := journal.RemoveGone(ctx, s.liveIncarnations())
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

// Usage measures the journal and names each file through the lineage of the
// sessions: a session the daemon holds by its name, one it no longer holds as
// unknown with the last name it had, and a file no lineage names as unknown.
func (s Service) Usage(ctx context.Context) (Report, error) {
	usage, err := s.catalog.Journal().Measure()
	if err != nil {
		return Report{}, err
	}
	names := map[string]string{fileKey(""): operatorFile}
	trees := map[string]string{fileKey(""): operatorFile}
	if s.directory != nil {
		lineage, lineageErr := s.lineage(ctx)
		if lineageErr != nil {
			return Report{}, lineageErr
		}
		for incarnation, root := range TreeRoots(lineage.parents()) {
			names[fileKey(incarnation)] = lineage.sessionName(incarnation)
			trees[fileKey(incarnation)] = lineage.treeName(root)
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

// PruneSession removes the journal of the session the daemon holds under
// name, and records the removal in the operator's journal. The journal of an
// earlier session of the same name is left to the prune of the sessions gone.
func (s Service) PruneSession(ctx context.Context, name string) (Removal, error) {
	if name == "" {
		return Removal{}, ErrOperatorJournal
	}
	if s.directory == nil {
		return Removal{}, ErrNoDirectory
	}
	held, ok := s.heldNamed(name)
	if !ok {
		return Removal{}, &NotHeldError{Family: s.catalog.family, Name: name}
	}
	removal, err := s.catalog.Journal().RemoveSession(ctx, held.Incarnation)
	return s.recordPrune(ctx, "session "+name, removal, err)
}

// NotHeldError reports a prune of a session name the daemon does not hold now.
type NotHeldError struct {
	Family string
	Name   string
}

func (e *NotHeldError) Error() string {
	return "the daemon holds no session named " + strconv.Quote(e.Name) + " now: `herrscher " + e.Family + " prune --gone` removes the journal of the sessions it no longer holds"
}

// PruneGone removes the journal of every session the daemon no longer holds, and records the removal.
func (s Service) PruneGone(ctx context.Context) (Removal, error) {
	if s.directory == nil {
		return Removal{}, ErrNoDirectory
	}
	removal, err := s.catalog.Journal().RemoveGone(ctx, s.liveIncarnations())
	return s.recordPrune(ctx, "sessions gone from the daemon", removal, err)
}

func (s Service) recordPrune(ctx context.Context, what string, removal Removal, err error) (Removal, error) {
	s.usage.forget()
	if err != nil {
		return removal, err
	}
	reason := "pruned the journal of " + what + ": " + strconv.Itoa(removal.Files) + " files, " + strconv.FormatInt(removal.Bytes, 10) + " bytes"
	if appendErr := s.append(ctx, Operator(), Entry{Instance: "*", Path: what, Op: OpPrune, Outcome: OutcomeDone, Bytes: removal.Bytes, Reason: reason}); appendErr != nil {
		return removal, &JournalError{Cause: appendErr}
	}
	return removal, nil
}
