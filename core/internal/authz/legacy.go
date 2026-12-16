package authz

import "strings"

// LegacyPaths returns the verb paths still listed by authz, before their family is migrated: an exact
// verb as its path, and a family pattern such as "role *" as its prefix.
func LegacyPaths() [][]string {
	var paths [][]string
	for _, verbs := range [][]string{
		viewerVerbs(), memberVerbs(), neverForSessions(), stewardAsks(), roleMapVerbs(),
		agentVerbs(), agentDenies(), sessionLifecycleVerbs(), sessionTitleVerbs(),
	} {
		for _, verb := range verbs {
			paths = append(paths, strings.Fields(strings.TrimSuffix(verb, " *")))
		}
	}
	return paths
}
