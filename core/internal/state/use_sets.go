package state

import "slices"

const maxUseParentDepth = 64

type useSets[T comparable] struct {
	keyOf    func(T) string
	agents   *map[string][]T
	defaults *[]T
}

type useCapture[T comparable] struct {
	agents   map[string][]T
	defaults []T
}

func (u useSets[T]) capture() useCapture[T] {
	return useCapture[T]{agents: cloneUses(*u.agents), defaults: slices.Clone(*u.defaults)}
}

func (u useSets[T]) restore(previous useCapture[T]) {
	*u.agents = cloneUses(previous.agents)
	*u.defaults = slices.Clone(previous.defaults)
}

func (u useSets[T]) setAgent(agentName string, entry T, use bool) {
	if *u.agents == nil {
		*u.agents = make(map[string][]T)
	}
	current := (*u.agents)[agentName]
	if current == nil {
		current = []T{}
	}
	(*u.agents)[agentName] = u.apply(current, entry, use)
}

func (u useSets[T]) setDefault(entry T, use bool) {
	*u.defaults = u.apply(*u.defaults, entry, use)
}

func (u useSets[T]) apply(entries []T, entry T, use bool) []T {
	if use {
		return withEntry(entries, entry, u.keyOf)
	}
	return withoutEntry(entries, u.keyOf(entry), u.keyOf)
}

func (u useSets[T]) prune(key string) {
	for agentName := range *u.agents {
		(*u.agents)[agentName] = withoutEntry((*u.agents)[agentName], key, u.keyOf)
	}
	*u.defaults = withoutEntry(*u.defaults, key, u.keyOf)
}

func (u useSets[T]) active(live *State, agentName, parent string, cut []T, depth int, cutOf func(*Session) []T) []T {
	names := u.inherited(live, agentName, parent, depth, cutOf)
	return slices.DeleteFunc(slices.Clone(names), func(entry T) bool { return slices.Contains(cut, entry) })
}

func (u useSets[T]) inherited(live *State, agentName, parent string, depth int, cutOf func(*Session) []T) []T {
	if declared, ok := (*u.agents)[agentName]; agentName != "" && ok {
		return declared
	}
	idx, found := live.sessionIndexLocked(parent)
	if found && depth < maxUseParentDepth {
		session := &live.Sessions[idx]
		return u.active(live, session.Agent, session.Parent, cutOf(session), depth+1, cutOf)
	}
	if agentName == "" {
		return *u.defaults
	}
	return nil
}

func (s *State) commitUseLocked(restore func()) error {
	if err := s.saveLocked(); err != nil {
		restore()
		return err
	}
	return nil
}

func cloneUses[Entry any](uses map[string][]Entry) map[string][]Entry {
	if uses == nil {
		return nil
	}
	cloned := make(map[string][]Entry, len(uses))
	for agentName := range uses {
		cloned[agentName] = slices.Clone(uses[agentName])
	}
	return cloned
}

func withoutEntry[T any](entries []T, key string, keyOf func(T) string) []T {
	return slices.DeleteFunc(slices.Clone(entries), func(entry T) bool { return keyOf(entry) == key })
}

func withEntry[T comparable](entries []T, entry T, keyOf func(T) string) []T {
	if slices.Contains(entries, entry) {
		return slices.Clone(entries)
	}
	return append(withoutEntry(entries, keyOf(entry), keyOf), entry)
}
