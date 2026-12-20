package authz

import "strings"

// LegacyPaths returns the verb paths authz still lists before their family is migrated.
func LegacyPaths() [][]string {
	var paths [][]string
	for _, verb := range legacyVerbs() {
		paths = append(paths, strings.Fields(strings.TrimSuffix(verb, " *")))
	}
	return paths
}

// LegacyFamilies returns the family prefixes authz still lists.
func LegacyFamilies() [][]string {
	var families [][]string
	for _, verb := range legacyVerbs() {
		if family, ok := strings.CutSuffix(verb, " *"); ok {
			families = append(families, strings.Fields(family))
		}
	}
	return families
}

func legacyVerbs() []string {
	var verbs []string
	for _, list := range [][]string{
		viewerVerbs(), memberVerbs(), neverForSessions(), stewardAsks(),
		agentVerbs(), agentDenies(), sessionLifecycleVerbs(), sessionTitleVerbs(),
	} {
		verbs = append(verbs, list...)
	}
	return verbs
}
