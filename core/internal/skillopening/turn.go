package skillopening

import "time"

// Turn collects the library skills one turn opened, from the markers of its reply and from the tool calls that opened them. Only a skill the library provided to the session, in the version it provided, counts, and each counts once.
type Turn struct {
	provided map[string]int
	pending  map[string]string
	seen     map[string]bool
	opened   []Opening
}

// NewTurn starts the collection of a turn whose session was provided the skills in provided, each with its version.
func NewTurn(provided map[string]int) *Turn {
	return &Turn{provided: provided, pending: make(map[string]string), seen: make(map[string]bool)}
}

// Started notes a tool call that is opening the named skill. The call counts only once it succeeds.
func (t *Turn) Started(callID, skill string) {
	if skill != "" {
		t.pending[callID] = skill
	}
}

// Succeeded counts the skill that the started call callID opened, when that call succeeded. A call that failed, or never finished, opens nothing.
func (t *Turn) Succeeded(callID string) {
	skill, ok := t.pending[callID]
	if !ok {
		return
	}
	delete(t.pending, callID)
	t.open(skill)
}

// Marked counts the skills a reply named with a marker.
func (t *Turn) Marked(names []string) {
	for _, name := range names {
		t.open(name)
	}
}

func (t *Turn) open(name string) {
	version, provided := t.provided[name]
	if !provided || t.seen[name] {
		return
	}
	t.seen[name] = true
	t.opened = append(t.opened, Opening{Skill: name, Version: version})
}

// Openings returns what the turn opened, stamped with the instant, the agent and the turn of the session. The sink adds the session and the project.
func (t *Turn) Openings(instant time.Time, agent, turn string) []Opening {
	out := make([]Opening, len(t.opened))
	for index, opening := range t.opened {
		opening.Time = instant
		opening.Agent = agent
		opening.Turn = turn
		out[index] = opening
	}
	return out
}
