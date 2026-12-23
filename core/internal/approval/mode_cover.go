package approval

func coverageTools() []string {
	return []string{toolRead, toolWebFetch, toolEdit, toolBash, toolAgent}
}

type coverageCell struct {
	decided Decision
	matched bool
}

func coverageCells() []coverageCell {
	return []coverageCell{
		{decided: Allow, matched: false},
		{decided: Allow, matched: true},
		{decided: Ask, matched: true},
		{decided: Deny, matched: true},
	}
}

type passage struct {
	possible   bool
	guaranteed bool
}

func passageOf(mode Mode, tool string, cell coverageCell) passage {
	if Judged(mode, tool, cell.decided, cell.matched) {
		return passage{possible: true}
	}
	passes := Apply(mode, tool, cell.decided, cell.matched) == Allow
	return passage{possible: passes, guaranteed: passes}
}

// Covers reports whether leader lets through without a human every call that worker may let through without one.
func Covers(leader, worker Mode) bool {
	if leader == worker {
		return true
	}
	for _, tool := range coverageTools() {
		for _, cell := range coverageCells() {
			if passageOf(worker, tool, cell).possible && !passageOf(leader, tool, cell).guaranteed {
				return false
			}
		}
	}
	return true
}
