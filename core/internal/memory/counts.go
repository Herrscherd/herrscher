package memory

import (
	"slices"
	"time"
)

const retained = 4096

// Tally is how often a memory was recalled, and when it last was.
type Tally struct {
	Recalls int
	Last    time.Time
}

// CountedTurn is a turn that recalled memories, and when it did.
type CountedTurn struct {
	ID string
	At time.Time
}

// Counts is what the ledger holds. Counted reports whether the orchestrator says which memories it recalls: without it no count is known. Forgotten holds when a memory was forgotten since the last recalls were added, and Turns the last turns already counted. Used is the estimated size of the memory block of the last turn that received one, nil until a turn did.
type Counts struct {
	Counted   bool
	Memories  map[string]Tally
	Forgotten map[string]time.Time
	Turns     []CountedTurn
	Used      *int
}

// Of returns the tally of the memory at key, and whether recalls are counted at all: a memory never recalled then has an empty tally.
func (c *Counts) Of(key string) (Tally, bool) {
	return c.Memories[key], c.Counted
}

// Forget drops the tally of the memory at key, and every recall of it before moment that is not added yet.
func (c *Counts) Forget(key string, moment time.Time) {
	delete(c.Memories, key)
	if c.Forgotten == nil {
		c.Forgotten = make(map[string]time.Time)
	}
	c.Forgotten[key] = moment
}

func (c *Counts) add(seen pending) {
	if c.Memories == nil {
		c.Memories = make(map[string]Tally)
	}
	c.Counted = c.Counted || seen.counted
	for key, times := range seen.recalls {
		c.recall(key, times)
	}
	if seen.used != nil {
		used := *seen.used
		c.Used = &used
	}
	c.Forgotten = nil
	c.Turns = lastOf(append(c.Turns, seen.turns...))
}

func (c *Counts) recall(key string, times []time.Time) {
	if cut, forgotten := c.Forgotten[key]; forgotten {
		times = slices.DeleteFunc(slices.Clone(times), func(at time.Time) bool { return !at.After(cut) })
	}
	if len(times) == 0 {
		return
	}
	tally := c.Memories[key]
	tally.Recalls += len(times)
	if last := slices.MaxFunc(times, time.Time.Compare); last.After(tally.Last) {
		tally.Last = last
	}
	c.Memories[key] = tally
}

func lastOf[Item any](items []Item) []Item {
	if len(items) <= retained {
		return items
	}
	return slices.Clone(items[len(items)-retained:])
}
