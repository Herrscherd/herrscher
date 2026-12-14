package state

import (
	"slices"
	"strings"
)

func renamedWords() map[string]string {
	return map[string]string{
		"ecrire":      string(ProjectRoleWrite),
		"lire":        string(ProjectRoleRead),
		"public-link": string(VisibilityPublic),
	}
}

func parseClosed[Word ~string](text string, values []Word) (Word, bool) {
	word := Word(strings.ToLower(strings.TrimSpace(text)))
	if slices.Contains(values, word) {
		return word, true
	}
	var zero Word
	return zero, false
}

func (s *State) renameLegacyWordsLocked() bool {
	dirty := false
	for pidx := range s.Projects {
		project := &s.Projects[pidx]
		project.Visibility = renamedWord(project.Visibility, &dirty)
		for midx := range project.Members {
			project.Members[midx].Role = renamedWord(project.Members[midx].Role, &dirty)
		}
		for jidx := range project.Journal {
			project.Journal[jidx].Role = renamedWord(project.Journal[jidx].Role, &dirty)
		}
		for eidx := range project.Elements {
			project.Elements[eidx].Visibility = renamedWord(project.Elements[eidx].Visibility, &dirty)
		}
	}
	for idx := range s.ProjectInvites {
		s.ProjectInvites[idx].Role = renamedWord(s.ProjectInvites[idx].Role, &dirty)
	}
	return dirty
}

func renamedWord[Word ~string](word Word, dirty *bool) Word {
	next, renamed := renamedWords()[string(word)]
	if !renamed {
		return word
	}
	*dirty = true
	return Word(next)
}
