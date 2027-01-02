package memory

import "time"

// Today is how many memories and turns recalled since the start of the day.
type Today struct {
	Memories int
	Turns    int
}

func (c *Counts) today(entries []Entry, now time.Time) Today {
	since := startOfDay(now)
	var today Today
	for index := range entries {
		if tally, recalled := c.Memories[entries[index].Key]; recalled && between(tally.Last, since, now) {
			today.Memories++
		}
	}
	for index := range c.Turns {
		if between(c.Turns[index].At, since, now) {
			today.Turns++
		}
	}
	return today
}

func startOfDay(now time.Time) time.Time {
	year, month, day := now.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, now.Location())
}

func between(at, since, now time.Time) bool {
	return !at.Before(since) && !at.After(now)
}
