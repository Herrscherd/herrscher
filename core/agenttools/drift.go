package agenttools

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

// Drift knows which sessions lost their self tools to a file edited by hand.
type Drift struct {
	mu      sync.Mutex
	present func(incarnation string, critical func(name string)) bool
	cut     func(session string) bool
	entries map[string][]string
}

func newDrift(present func(incarnation string, critical func(name string)) bool) *Drift {
	return &Drift{present: present, entries: make(map[string][]string)}
}

// WatchDrift follows the sessions of store, so an entry is renamed and removed with its session.
func WatchDrift(store *state.State) *Drift {
	drift := newDrift(store.WhileSessionPresent)
	drift.cut = store.SelfToolsCut
	store.OnSessionRemoved(drift.clear)
	store.OnSessionRenamed(drift.rename)
	return drift
}

func (d *Drift) recordIfPresent(incarnation string, paths []string) (string, bool) {
	var name string
	recorded := d.present(incarnation, func(current string) {
		name = current
		d.record(current, paths)
	})
	return name, recorded
}

func (d *Drift) currentName(incarnation, launchedAs string) string {
	name := launchedAs
	d.present(incarnation, func(current string) { name = current })
	return name
}

func (d *Drift) clearIfPresent(incarnation string) {
	d.present(incarnation, d.clear)
}

func (d *Drift) record(session string, paths []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.entries[session] = paths
}

func (d *Drift) clear(session string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.entries, session)
}

func (d *Drift) rename(oldName, newName string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	paths, known := d.entries[oldName]
	if !known {
		return
	}
	delete(d.entries, oldName)
	d.entries[newName] = paths
}

func (d *Drift) missing() []string {
	entries := d.snapshot()
	var out []string
	for _, session := range slices.Sorted(maps.Keys(entries)) {
		if d.cut != nil && d.cut(session) {
			continue
		}
		for _, path := range entries[session] {
			out = append(out, session+": "+path)
		}
	}
	return out
}

func (d *Drift) snapshot() map[string][]string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return maps.Clone(d.entries)
}

func handEditedPaths(err error) []string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var paths []string
		for _, inner := range joined.Unwrap() {
			paths = append(paths, handEditedPaths(inner)...)
		}
		return paths
	}
	hand, ok := errors.AsType[*agent.HandEditedError](err)
	if !ok {
		return nil
	}
	return []string{hand.Path}
}

// Preparer returns what writes the self tools of a session before it starts, warning of each file edited by hand.
func Preparer(provision Provision, log *slog.Logger, drift *Drift, warn func(session, path string)) func(context.Context, supervisor.Session) {
	return func(ctx context.Context, sess supervisor.Session) {
		if provision == nil || sess.Worktree == "" {
			return
		}
		err := provision(ctx, sess.Name)
		edited := handEditedPaths(err)
		switch {
		case len(edited) > 0:
			if name, recorded := drift.recordIfPresent(sess.Incarnation, edited); recorded {
				for _, path := range edited {
					warn(name, path)
				}
			}
		case err == nil:
			drift.clearIfPresent(sess.Incarnation)
		}
		if err != nil {
			log.Warn("self tools not fully materialized", "session", drift.currentName(sess.Incarnation, sess.Name), "err", err)
		}
	}
}
