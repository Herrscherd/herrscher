package skilllibrary

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/pulse"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	watchEvery = 5 * time.Minute
	watchLimit = 500
)

// WatchNeeds is what the watch is built from. Lend opens the memory for one search, and NoMemory tells the failure of a machine that has no memory at all, for which watching is pointless.
type WatchNeeds struct {
	Lend     plugin.MemoryLender
	NoMemory func(error) bool
	Announce func(contracts.Notice)
}

// Watch announces the skills that appear in the memory and wait for an approval.
type Watch struct {
	needs  WatchNeeds
	seen   map[string]struct{}
	primed bool
}

// NewWatch returns a watch that has seen no skill yet. The skills of its first search are known, not new.
func NewWatch(needs WatchNeeds) *Watch {
	return &Watch{needs: needs, seen: make(map[string]struct{})}
}

// Run searches the memory at once, then every five minutes until ctx ends. It returns when the machine has no memory.
func (w *Watch) Run(ctx context.Context) {
	if !w.step(ctx) {
		return
	}
	pulse.Every(ctx, watchEvery, func(ctx context.Context) { w.step(ctx) })
}

func (w *Watch) step(ctx context.Context) bool {
	found, err := w.Skills(ctx)
	if err == nil {
		w.observe(found)
		return true
	}
	if ctx.Err() == nil {
		slog.Warn("skill watch search failed", "err", err)
	}
	return !w.needs.NoMemory(err)
}

// Skills returns the skills the memory holds.
func (w *Watch) Skills(ctx context.Context) ([]memory.Node, error) {
	var found []memory.Node
	_, err := w.needs.Lend(ctx, func(mem memory.Memory) (contracts.Result, error) {
		var searchErr error
		found, searchErr = mem.Search(ctx, memory.Query{Kinds: []memory.NodeKind{memory.KindSkill}, Limit: watchLimit})
		return contracts.Result{}, searchErr
	})
	return found, err
}

func (w *Watch) observe(found []memory.Node) {
	known := w.primed
	w.primed = true
	for _, skill := range found {
		if _, seen := w.seen[skill.Key]; seen {
			continue
		}
		w.seen[skill.Key] = struct{}{}
		if known && awaitsApproval(skill) {
			w.needs.Announce(contracts.Notice{Code: contracts.CodeSkillPending, Args: []contracts.Arg{contracts.Text("Key", skill.Key)}})
		}
	}
}

func awaitsApproval(skill memory.Node) bool {
	return skills.StateOf(skill) == memory.StateActive && skill.Meta[memory.MetaApproved] == ""
}
