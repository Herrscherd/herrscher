package coordination

import "sync"

type cohorts struct {
	mu         sync.Mutex
	reported   map[string]map[string]bool
	expected   map[string]int
	orphans    map[string]string
	deliveries map[string]gate
}

func newCohorts() *cohorts {
	return &cohorts{
		reported:   make(map[string]map[string]bool),
		expected:   make(map[string]int),
		orphans:    make(map[string]string),
		deliveries: make(map[string]gate),
	}
}

type tally struct {
	done     int
	expected int
	sealed   bool
	again    bool
}

func (c *cohorts) report(lead, worker string) tally {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.reported[lead] == nil {
		c.reported[lead] = make(map[string]bool)
	}
	again := c.reported[lead][worker]
	c.reported[lead][worker] = true
	expected, sealed := c.expected[lead]
	return tally{done: len(c.reported[lead]), expected: expected, sealed: sealed, again: again}
}

func (c *cohorts) takeBackReport(lead, worker string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.reported[lead], worker)
}

func (c *cohorts) seal(lead string, expected int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expected[lead] = expected
}

func (c *cohorts) join(lead string) (tally, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	reported, hasReported := c.reported[lead]
	expected, sealed := c.expected[lead]
	return tally{done: len(reported), expected: expected, sealed: sealed}, hasReported || sealed
}

func (c *cohorts) size(sessions []Session, lead string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	count := 0
	for idx := range sessions {
		if sessions[idx].Parent == lead && !c.isOrphan(sessions[idx].Name, sessions[idx].Incarnation) {
			count++
		}
	}
	return count
}

func (c *cohorts) markOrphan(name, incarnation string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.orphans[name] = incarnation
}

func (c *cohorts) unmarkOrphan(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.orphans, name)
}

func (c *cohorts) holdsOrphan(name, incarnation string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isOrphan(name, incarnation)
}

func (c *cohorts) isOrphan(name, incarnation string) bool {
	marked, found := c.orphans[name]
	return found && marked == incarnation
}

func (c *cohorts) deliveryTo(lead string) gate {
	c.mu.Lock()
	defer c.mu.Unlock()
	delivery, found := c.deliveries[lead]
	if !found {
		delivery = newGate()
		c.deliveries[lead] = delivery
	}
	return delivery
}

func (c *cohorts) forget(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.reported, name)
	delete(c.expected, name)
	delete(c.orphans, name)
	for lead, workers := range c.reported {
		delete(workers, name)
		if len(workers) == 0 {
			delete(c.reported, lead)
		}
	}
}
