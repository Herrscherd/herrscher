package authz

import "strings"

// LegacyPaths returns the verb paths still listed by authz, before their family is migrated.
func LegacyPaths() [][]string {
	var paths [][]string
	for _, verb := range legacyVerbs() {
		paths = append(paths, strings.Fields(verb))
	}
	return paths
}

func legacyVerbs() []string {
	var verbs []string
	for _, list := range [][]string{
		viewerVerbs(), memberVerbs(), stewardAsks(),
		agentVerbs(), agentDenies(), sessionLifecycleVerbs(), sessionTitleVerbs(),
	} {
		verbs = append(verbs, list...)
	}
	return verbs
}
