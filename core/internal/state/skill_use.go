package state

import (
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func skillKeyOf(activation skilllibrary.Activation) string {
	return activation.Name
}

func noSkillCut(*Session) []skilllibrary.Activation {
	return nil
}

func (s *State) skillUse() useSets[skilllibrary.Activation] {
	return useSets[skilllibrary.Activation]{keyOf: skillKeyOf, agents: &s.SkillAgentUse, defaults: &s.SkillDefaultUse}
}

// SetSkillAgentUse adds activation to the set of agent agentName, replacing an earlier activation of the same skill, or removes the skill from that set, and reports whether that set is then empty, so that the agent no longer inherits its parent's set.
func (s *State) SetSkillAgentUse(agentName string, activation skilllibrary.Activation, use bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	activation, err := skilllibrary.NewActivation(activation.Name, activation.Condition)
	if err != nil {
		return false, err
	}
	uses := s.skillUse()
	previous := uses.capture()
	uses.setAgent(agentName, activation, use)
	if err := s.commitUseLocked(func() { uses.restore(previous) }); err != nil {
		return false, err
	}
	entries, declared := s.SkillAgentUse[agentName]
	return declared && len(entries) == 0, nil
}

// SetSkillDefaultUse adds activation to the default set, which every session without an agent uses, replacing an earlier activation of the same skill, or removes the skill from it.
func (s *State) SetSkillDefaultUse(activation skilllibrary.Activation, use bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	activation, err := skilllibrary.NewActivation(activation.Name, activation.Condition)
	if err != nil {
		return err
	}
	uses := s.skillUse()
	previous := uses.capture()
	uses.setDefault(activation, use)
	return s.commitUseLocked(func() { uses.restore(previous) })
}

// SkillActivationsFor returns the skill activations a session with the agent agentName and the parent session parent uses. A session whose agent declares no set inherits its parent's, as MCP servers are inherited.
func (s *State) SkillActivationsFor(agentName, parent string) []skilllibrary.Activation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.skillUse().active(s, agentName, parent, nil, 0, noSkillCut)
}

// SkillNamesInUse returns the names of the skills that any set holds, the agents' and the default one, so that a name a set cites is held by the library wherever it is not active.
func (s *State) SkillNamesInUse() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make(map[string]bool, len(s.SkillDefaultUse))
	for _, entries := range s.SkillAgentUse {
		addSkillNames(names, entries)
	}
	addSkillNames(names, s.SkillDefaultUse)
	return names
}

func addSkillNames(names map[string]bool, entries []skilllibrary.Activation) {
	for _, entry := range entries {
		names[entry.Name] = true
	}
}

// SkillAgentUseHas reports whether the set of agent agentName holds a skill called name.
func (s *State) SkillAgentUseHas(agentName, name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return containsSkill(s.SkillAgentUse[agentName], name)
}

// SkillDefaultUseHas reports whether the default set holds a skill called name.
func (s *State) SkillDefaultUseHas(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return containsSkill(s.SkillDefaultUse, name)
}

func containsSkill(entries []skilllibrary.Activation, name string) bool {
	return slices.ContainsFunc(entries, func(entry skilllibrary.Activation) bool {
		return entry.Name == name
	})
}

// SkillUsesAll returns, for every skill that some set cites, the sets that cite it, read in one pass over the state.
func (s *State) SkillUsesAll() map[string][]skilllibrary.SkillUse {
	s.mu.Lock()
	defer s.mu.Unlock()
	byName := make(map[string][]skilllibrary.SkillUse)
	for agentName, entries := range s.SkillAgentUse {
		addUses(byName, agentName, entries)
	}
	addUses(byName, "", s.SkillDefaultUse)
	return byName
}

func addUses(byName map[string][]skilllibrary.SkillUse, agentName string, entries []skilllibrary.Activation) {
	for _, entry := range entries {
		byName[entry.Name] = append(byName[entry.Name], skilllibrary.SkillUse{Agent: agentName, Condition: entry.Condition})
	}
}
