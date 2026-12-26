package coordination

import (
	"strings"
	"unicode"
)

func wordsOf(task string) map[string]bool {
	words := make(map[string]bool)
	for _, word := range strings.FieldsFunc(strings.ToLower(task), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		words[word] = true
	}
	return words
}

func pickAgent(roster []Agent, task string) (Agent, bool) {
	words := wordsOf(task)
	best, bestScore := Agent{}, 0
	for idx := range roster {
		agent, score := &roster[idx], 0
		for _, tag := range agent.Tags {
			if words[strings.ToLower(tag)] {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = *agent, score
		}
	}
	return best, bestScore > 0
}

func pickForRole(roster []Agent, role, task string) (Agent, bool) {
	var readable, broken []Agent
	for idx := range roster {
		if roster[idx].RolesErr != nil {
			broken = append(broken, roster[idx])
		} else if _, declared := roster[idx].Roles[role]; declared {
			readable = append(readable, roster[idx])
		}
	}
	if chosen, found := pickAgent(readable, task); found {
		return chosen, true
	}
	return pickAgent(broken, task)
}
