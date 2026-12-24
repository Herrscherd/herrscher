package organisation

import (
	"maps"
	"slices"
)

// Turn is one paid turn: who ran it, on which connection, and what it used.
type Turn struct {
	Person     string
	Connection string
	In         int64
	Out        int64
	Cost       float64
}

// UsageQuery is what a usage report covers. An empty Period is the default one, and an empty Member every member.
type UsageQuery struct {
	Period string
	Member string
}

// UsageLine adds up the turns of one connection or of one member, which Key names.
type UsageLine struct {
	Key   string
	Calls int
	In    int64
	Out   int64
	Cost  float64
}

// UsageReport is what the connections of an organisation were used for. Connections is empty for a member who does not administer it.
type UsageReport struct {
	Org         string
	Connections []UsageLine
	Members     []UsageLine
}

type tally map[string]UsageLine

func (t tally) add(key string, turn Turn) {
	line := t[key]
	line.Key = key
	line.Calls++
	line.In += turn.In
	line.Out += turn.Out
	line.Cost += turn.Cost
	t[key] = line
}

func (t tally) lines() []UsageLine {
	lines := make([]UsageLine, 0, len(t))
	for _, key := range slices.Sorted(maps.Keys(t)) {
		lines = append(lines, t[key])
	}
	return lines
}

func usageOf(org string, turns []Turn, owned []string, member string) UsageReport {
	connections, members := make(tally), make(tally)
	for _, turn := range turns {
		if !slices.Contains(owned, turn.Connection) || (member != "" && turn.Person != member) {
			continue
		}
		members.add(turn.Person, turn)
		connections.add(turn.Connection, turn)
	}
	return UsageReport{Org: org, Connections: connections.lines(), Members: members.lines()}
}
