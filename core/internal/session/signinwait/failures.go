package signinwait

import (
	"slices"
	"strings"
	"sync"
	"time"
)

// Failures remembers since when the last turn of each session has failed. Its zero value is ready, a nil
// one remembers nothing. It is safe for concurrent use.
type Failures struct {
	mu     sync.Mutex
	failed map[string]time.Time
}

// Clear forgets the failure of a session that works again.
func (f *Failures) Clear(session string) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.failed, session)
}

// Fail records that a turn of the session has failed.
func (f *Failures) Fail(session string, failedAt time.Time) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failed == nil {
		f.failed = make(map[string]time.Time)
	}
	f.failed[session] = failedAt
}

// Oldest returns which of the sessions has been failing for the longest time, the first by name when two
// failed together, and false when none has.
func (f *Failures) Oldest(sessions []string) (string, bool) {
	if f == nil {
		return "", false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	failing := slices.DeleteFunc(slices.Clone(sessions), func(name string) bool {
		_, failed := f.failed[name]
		return !failed
	})
	if len(failing) == 0 {
		return "", false
	}
	return slices.MinFunc(failing, func(left, right string) int {
		if order := f.failed[left].Compare(f.failed[right]); order != 0 {
			return order
		}
		return strings.Compare(left, right)
	}), true
}
