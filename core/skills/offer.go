package skills

import (
	"cmp"
	"slices"
	"strings"
)

// Origin says where a skill a session may be offered comes from. The engine searches the origins in the order of their values.
type Origin uint8

// The origins of a skill.
const (
	OriginLearned Origin = iota + 1
	OriginInstalled
	OriginConfigured
)

// Candidate is a skill a session may be offered. Key orders it among the skills of its origin and, for a learned one, names the agent that owns it. Projected says that a learned skill is written to a session's projection.
type Candidate struct {
	Key       string
	Name      string
	Origin    Origin
	Projected bool
}

const learnedOwnerPrefix = "agents/"

func (c Candidate) owner() string {
	rest, owned := strings.CutPrefix(c.Key, learnedOwnerPrefix)
	name, _, nested := strings.Cut(rest, "/")
	if c.Origin != OriginLearned || !owned || !nested {
		return ""
	}
	return name
}

// Offered reports, for each candidate, whether a session finds it: a learned skill of an agent in the sessions of that agent, any other in a session without an agent. Under one name a session keeps the first in the order the engine searches, and a private learned skill comes before a shared one.
func Offered(candidates []Candidate) []bool {
	offered := make([]bool, len(candidates))
	for _, idx := range keptFor("", candidates) {
		offered[idx] = true
	}
	for _, agent := range ownersOf(candidates) {
		for _, idx := range keptFor(agent, candidates) {
			if candidates[idx].owner() == agent {
				offered[idx] = true
			}
		}
	}
	return offered
}

func ownersOf(candidates []Candidate) []string {
	var owners []string
	for _, candidate := range candidates {
		if owner := candidate.owner(); owner != "" && !slices.Contains(owners, owner) {
			owners = append(owners, owner)
		}
	}
	return owners
}

func keptFor(agent string, candidates []Candidate) []int {
	var found []int
	for idx, candidate := range candidates {
		if candidate.reaches(agent) {
			found = append(found, idx)
		}
	}
	slices.SortStableFunc(found, func(left, right int) int {
		return compareSearched(candidates[left], candidates[right])
	})
	names := make([]string, len(found))
	for pos, idx := range found {
		names[pos] = candidates[idx].Name
	}
	kept := Retained(names)
	var out []int
	for pos, idx := range found {
		if kept[pos] {
			out = append(out, idx)
		}
	}
	return out
}

func (c Candidate) reaches(agent string) bool {
	if c.Origin != OriginLearned {
		return true
	}
	owner := c.owner()
	return c.Projected && (owner == "" || owner == agent)
}

func compareSearched(left, right Candidate) int {
	return cmp.Or(
		cmp.Compare(left.Origin, right.Origin),
		cmp.Compare(sharedRank(left), sharedRank(right)),
		cmp.Compare(left.Key, right.Key),
	)
}

func sharedRank(candidate Candidate) int {
	if candidate.owner() == "" {
		return 1
	}
	return 0
}
