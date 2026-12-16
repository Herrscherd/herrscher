package authz

import "strings"

// LegacyPaths returns the exact verb paths still listed by authz, before their family is migrated.
func LegacyPaths() [][]string {
	var paths [][]string
	for _, verbs := range [][]string{
		viewerVerbs(), memberVerbs(), neverForSessions(), stewardAsks(), roleMapVerbs(),
		agentVerbs(), agentDenies(), sessionLifecycleVerbs(), sessionTitleVerbs(),
	} {
		for _, verb := range verbs {
			if !strings.Contains(verb, "*") {
				paths = append(paths, strings.Fields(verb))
			}
		}
	}
	return paths
}
