package state

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Errors of a skill activation, matched with errors.Is.
var (
	ErrNoSkillName    = errors.New("a skill activation names the skill it activates")
	ErrSkillCondition = errors.New("a skill condition is a relative path inside the session directory, with optional glob wildcards")
)

// SkillActivation puts one skill of the library in a set. A non-empty Condition is a clean relative path, possibly with glob wildcards, that must match something in the session directory for the skill to be active there.
type SkillActivation struct {
	Name      string `json:"name"`
	Condition string `json:"condition,omitempty"`
}

// NewSkillActivation returns the activation of the skill called name, its condition parsed once: an empty when means no condition, otherwise a relative slash path that stays inside the session directory.
func NewSkillActivation(name, when string) (SkillActivation, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return SkillActivation{}, ErrNoSkillName
	}
	condition := strings.TrimSpace(when)
	if condition == "" {
		return SkillActivation{Name: name}, nil
	}
	clean := path.Clean(condition)
	if !fs.ValidPath(clean) || clean == "." || strings.ContainsRune(clean, 0) {
		return SkillActivation{}, fmt.Errorf("%q: %w", when, ErrSkillCondition)
	}
	if _, err := path.Match(clean, ""); err != nil {
		return SkillActivation{}, fmt.Errorf("%q: %w", when, ErrSkillCondition)
	}
	return SkillActivation{Name: name, Condition: clean}, nil
}

func skillKeyOf(activation SkillActivation) string {
	return activation.Name
}

func noSkillCut(*Session) []SkillActivation {
	return nil
}

func (s *State) skillUse() useSets[SkillActivation] {
	return useSets[SkillActivation]{keyOf: skillKeyOf, agents: &s.SkillAgentUse, defaults: &s.SkillDefaultUse}
}

// SetSkillAgentUse adds activation to the set of agent agentName, replacing an earlier activation of the same skill, or removes the skill from that set, and reports whether that set is then empty, so that the agent no longer inherits its parent's set.
func (s *State) SetSkillAgentUse(agentName string, activation SkillActivation, use bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	activation, err := NewSkillActivation(activation.Name, activation.Condition)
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
func (s *State) SetSkillDefaultUse(activation SkillActivation, use bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	activation, err := NewSkillActivation(activation.Name, activation.Condition)
	if err != nil {
		return err
	}
	uses := s.skillUse()
	previous := uses.capture()
	uses.setDefault(activation, use)
	return s.commitUseLocked(func() { uses.restore(previous) })
}

// SkillActivationsFor returns the skill activations a session with the agent agentName and the parent session parent uses. A session whose agent declares no set inherits its parent's, as MCP servers are inherited.
func (s *State) SkillActivationsFor(agentName, parent string) []SkillActivation {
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

func addSkillNames(names map[string]bool, entries []SkillActivation) {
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

func containsSkill(entries []SkillActivation, name string) bool {
	return slices.ContainsFunc(entries, func(entry SkillActivation) bool {
		return entry.Name == name
	})
}
