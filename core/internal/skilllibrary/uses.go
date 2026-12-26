package skilllibrary

import (
	"cmp"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// SkillUse is one set that cites a skill of the library: the set of the agent named Agent, or the default set when Agent is empty, with the condition the skill carries there.
type SkillUse struct {
	Agent     string
	Condition string
}

// UsesOf returns the sets that cite the skill called name, the agents' sets and the default set. Only the local operator sees them, as only the local operator may activate a skill and sees every agent; for anyone else the answer is empty.
func (d *Desk) UsesOf(actor authz.Actor, name string) []SkillUse {
	if !actor.IsLocal() {
		return nil
	}
	uses := slices.Clone(d.usesByName()[name])
	return uses
}

func compareUses(first, second SkillUse) int {
	if first.Agent != second.Agent {
		if first.Agent == "" {
			return 1
		}
		if second.Agent == "" {
			return -1
		}
		return cmp.Compare(first.Agent, second.Agent)
	}
	return cmp.Compare(first.Condition, second.Condition)
}
